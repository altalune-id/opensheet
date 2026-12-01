package sheet

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/tenant"
)

//nolint:gochecknoglobals // OTel tracer is a package-level fixture, not runtime state.
var tracer trace.Tracer = otel.Tracer("altalune.id/opensheet/internal/sheet")

// Capabilities reports config-derived feature flags the service must honour.
type Capabilities interface {
	PublicSheetsEnabled() bool
}

// Service is the sheets driving port.
type Service struct {
	store      Store
	log        *slog.Logger
	unexpected apperror.UnexpectedFunc
	caps       Capabilities
	snaps      SnapshotStore
	attempts   IdempotencyStore
	publish    *PublishWorkflow
	invalidate invalidator
	limits     limits.Checker
	uow        tenant.UnitOfWork
	audit      audit.Recording
}

// NewService binds the service to its dependencies.
func NewService(
	store Store,
	log *slog.Logger,
	unexpected apperror.UnexpectedFunc,
	caps Capabilities,
	snaps SnapshotStore,
	attempts IdempotencyStore,
	publish *PublishWorkflow,
	opts ...Option,
) *Service {
	o := optionsOf(opts)
	return &Service{
		store:      store,
		log:        log.With("module", "sheet"),
		unexpected: unexpected,
		caps:       caps,
		snaps:      snaps,
		attempts:   attempts,
		publish:    publish,
		invalidate: invalidator{queue: o.queue, unexpected: unexpected},
		limits:     o.limits,
		uow:        o.uow,
		audit:      o.audit,
	}
}

// Create publishes a spreadsheet tab under the requested slug in the caller's tenant scope.
func (s *Service) Create(ctx context.Context, req CreateRequest) (*Sheet, error) {
	return s.create(ctx, req, true)
}

func (s *Service) create(ctx context.Context, req CreateRequest, checkEnableWrites bool) (*Sheet, error) {
	ctx, span := tracer.Start(ctx, "sheet.Create",
		trace.WithAttributes(
			attribute.String("spreadsheet_id", req.SpreadsheetID.String()),
			attribute.String("sheet.slug", req.Slug),
		))
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	span.SetAttributes(
		attribute.String("org_id", tc.OrgID.String()),
		attribute.String("project_id", tc.ProjectID.String()),
	)

	if err := authz.Can(ctx, authz.SheetsAdmin); err != nil {
		span.RecordError(err)
		return nil, err
	}
	if checkEnableWrites && req.Writable {
		if err := authz.Can(ctx, authz.SheetsEnableWrites); err != nil {
			span.RecordError(err)
			return nil, err
		}
	}
	if err := s.gatePublic(req.Visibility, req.Slug); err != nil {
		span.RecordError(err)
		return nil, err
	}

	sh, err := New(NewParams{
		OrgID:         tc.OrgID,
		ProjectID:     tc.ProjectID,
		SpreadsheetID: req.SpreadsheetID,
		Tab:           req.Tab,
		Slug:          req.Slug,
		Visibility:    req.Visibility,
		CacheTTL:      req.CacheTTL,
		Writable:      req.Writable,
	})
	if err != nil {
		span.RecordError(err)
		return nil, err
	}

	_, err = s.store.BySlug(ctx, tc.OrgID, tc.ProjectID, req.Slug)
	if err == nil {
		return nil, &AlreadyExistsError{Field: "slug", Value: req.Slug}
	}
	if !IsNotFoundError(err) {
		span.RecordError(err)
		return nil, s.unexpected(ctx, "sheet.Create: bySlug", err,
			"org_id", tc.OrgID, "project_id", tc.ProjectID, "slug", req.Slug)
	}

	if err := s.PublishAllowed(ctx, 1); err != nil {
		span.RecordError(err)
		return nil, err
	}

	// SECURITY: publish fails closed — a Google failure creates nothing, so the id contract cannot be skipped under load.
	state, _, err := s.publish.Validate(ctx, req.SpreadsheetID, req.Tab)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	validatedAt := time.Now().UTC()
	sh.ValidatedAt = &validatedAt
	sh.ContractOK = state.OK
	sh.ContractReason = state.Reason
	sh.SoftDelete = state.SoftDelete
	sh.HeaderColumns = state.HeaderColumns

	if err := s.saveNew(ctx, tc, sh); err != nil {
		span.RecordError(err)
		return nil, err
	}
	span.SetAttributes(attribute.String("sheet.id", sh.ID.String()))
	return sh, nil
}

// PublishTab returns the writable key sheet published under slug for spreadsheetID's tab, creating it when the slug is free; a slug another spreadsheet holds is an *AlreadyExistsError.
func (s *Service) PublishTab(ctx context.Context, spreadsheetID uuid.UUID, tab, slug string) (*Sheet, error) {
	if err := authz.Can(ctx, authz.SheetsAdmin); err != nil {
		return nil, err
	}
	sh, err := s.BySlug(ctx, slug)
	if err == nil {
		if sh.SpreadsheetID != spreadsheetID {
			return nil, &AlreadyExistsError{Field: "slug", Value: slug}
		}
		return sh, nil
	}
	if !IsNotFoundError(err) {
		return nil, err
	}
	return s.create(ctx, CreateRequest{
		SpreadsheetID: spreadsheetID, Tab: tab, Slug: slug, Visibility: VisibilityKey, Writable: true,
	}, false)
}

// ByID returns the identified sheet when it belongs to the caller's tenant scope.
func (s *Service) ByID(ctx context.Context, id uuid.UUID) (*Sheet, error) {
	ctx, span := tracer.Start(ctx, "sheet.ByID",
		trace.WithAttributes(attribute.String("sheet.id", id.String())))
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	sh, err := s.loadScoped(ctx, span, tc, id, "sheet.ByID")
	if err != nil {
		return nil, err
	}
	return redacted(ctx, sh)[0], nil
}

// BySlug returns the sheet published under slug in the caller's project scope.
func (s *Service) BySlug(ctx context.Context, slug string) (*Sheet, error) {
	ctx, span := tracer.Start(ctx, "sheet.BySlug",
		trace.WithAttributes(attribute.String("sheet.slug", slug)))
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	span.SetAttributes(
		attribute.String("org_id", tc.OrgID.String()),
		attribute.String("project_id", tc.ProjectID.String()),
	)

	sh, err := s.store.BySlug(ctx, tc.OrgID, tc.ProjectID, slug)
	if err != nil {
		span.RecordError(err)
		if IsNotFoundError(err) {
			return nil, err
		}
		return nil, s.unexpected(ctx, "sheet.BySlug: bySlug", err,
			"org_id", tc.OrgID, "project_id", tc.ProjectID, "slug", slug)
	}
	return redacted(ctx, sh)[0], nil
}

// List returns every sheet in the caller's project scope.
func (s *Service) List(ctx context.Context) ([]*Sheet, error) {
	ctx, span := tracer.Start(ctx, "sheet.List")
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	span.SetAttributes(
		attribute.String("org_id", tc.OrgID.String()),
		attribute.String("project_id", tc.ProjectID.String()),
	)
	if err := authz.Can(ctx, authz.SheetsRead); err != nil {
		span.RecordError(err)
		return nil, err
	}

	out, err := s.store.List(ctx, tc.OrgID, tc.ProjectID)
	if err != nil {
		span.RecordError(err)
		return nil, s.unexpected(ctx, "sheet.List: list", err,
			"org_id", tc.OrgID, "project_id", tc.ProjectID)
	}
	return redacted(ctx, out...), nil
}

// Update applies the non-nil fields of in to the identified sheet.
func (s *Service) Update(ctx context.Context, id uuid.UUID, in UpdateInput) (*Sheet, error) {
	ctx, span := tracer.Start(ctx, "sheet.Update",
		trace.WithAttributes(attribute.String("sheet.id", id.String())))
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	if err := authz.Can(ctx, authz.SheetsAdmin); err != nil {
		span.RecordError(err)
		return nil, err
	}

	if in.Visibility != nil {
		if gErr := s.gatePublic(*in.Visibility, ""); gErr != nil {
			span.RecordError(gErr)
			return nil, gErr
		}
	}

	sh, err := s.loadScoped(ctx, span, tc, id, "sheet.Update")
	if err != nil {
		return nil, err
	}

	if in.Visibility != nil {
		if pErr := sh.Publish(*in.Visibility); pErr != nil {
			span.RecordError(pErr)
			return nil, pErr
		}
	}
	if in.CacheTTL != nil {
		if tErr := sh.SetTTL(*in.CacheTTL); tErr != nil {
			span.RecordError(tErr)
			return nil, tErr
		}
	}
	writableAfter := sh.Writable
	if in.Writable != nil {
		writableAfter = *in.Writable
	}
	retab := in.Tab != nil && *in.Tab != sh.Tab
	if writableAfter && (!sh.Writable || retab) {
		if err := authz.Can(ctx, authz.SheetsEnableWrites); err != nil {
			span.RecordError(err)
			return nil, err
		}
	}
	if in.Tab != nil {
		sh.Retab(*in.Tab)
	}
	writesChanged := writableAfter != sh.Writable
	if in.Writable != nil {
		sh.SetWritable(*in.Writable)
	}

	save := func(ctx context.Context) error {
		if err := s.store.Save(ctx, sh); err != nil {
			if IsAlreadyExistsError(err) {
				return err
			}
			span.RecordError(err)
			return s.unexpected(ctx, "sheet.Update: save", err, "sheet_id", id)
		}
		return nil
	}
	if writesChanged {
		err = s.audit.Do(ctx, func(ctx context.Context) (audit.Event, error) { return writesEvent(sh), save(ctx) })
	} else {
		err = save(ctx)
	}
	if err != nil {
		return nil, err
	}
	s.dropSnapshots(ctx, "sheet.Update", id)
	return sh, nil
}

// Delete unpublishes the identified sheet.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "sheet.Delete",
		trace.WithAttributes(attribute.String("sheet.id", id.String())))
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	if err := authz.Can(ctx, authz.SheetsAdmin); err != nil {
		span.RecordError(err)
		return err
	}
	if _, err := s.loadScoped(ctx, span, tc, id, "sheet.Delete"); err != nil {
		return err
	}
	if err := s.store.Delete(ctx, id); err != nil {
		span.RecordError(err)
		if IsNotFoundError(err) {
			return err
		}
		return s.unexpected(ctx, "sheet.Delete: delete", err, "sheet_id", id)
	}
	s.dropSnapshots(ctx, "sheet.Delete", id)
	return nil
}

// PurgeCache drops every cached tab of the identified sheet in the caller's tenant scope.
func (s *Service) PurgeCache(ctx context.Context, id uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "sheet.PurgeCache",
		trace.WithAttributes(attribute.String("sheet.id", id.String())))
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	if err := authz.Can(ctx, authz.CachePurge); err != nil {
		span.RecordError(err)
		return err
	}
	sh, err := s.loadScoped(ctx, span, tc, id, "sheet.PurgeCache")
	if err != nil {
		return err
	}
	if err := s.snaps.PurgeSheet(ctx, sh.ID); err != nil {
		span.RecordError(err)
		return s.unexpected(ctx, "sheet.PurgeCache: purge", err, "sheet_id", id)
	}
	s.invalidate.announce(ctx, "sheet.PurgeCache", sh.ID, "")
	return nil
}

// NOTE: the change already saved, so a purge failure is reported rather than returned, and every replica is still told.
func (s *Service) dropSnapshots(ctx context.Context, op string, id uuid.UUID) {
	if err := s.snaps.PurgeSheet(ctx, id); err != nil {
		_ = s.unexpected(ctx, op+": purge snapshots", err, "sheet_id", id)
	}
	s.invalidate.announce(ctx, op, id, "")
}

// SweepWriteAttempts deletes the caller tenant's expired write attempts and reports how many went.
func (s *Service) SweepWriteAttempts(ctx context.Context) (int, error) {
	ctx, span := tracer.Start(ctx, "sheet.SweepWriteAttempts")
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return 0, err
	}
	span.SetAttributes(attribute.String("org_id", tc.OrgID.String()))

	n, err := s.attempts.DeleteExpired(ctx)
	if err != nil {
		span.RecordError(err)
		return 0, s.unexpected(ctx, "sheet.SweepWriteAttempts: delete expired", err, "org_id", tc.OrgID)
	}
	span.SetAttributes(attribute.Int("sheet.write_attempts_swept", n))
	return n, nil
}

// SweepSnapshots deletes the caller tenant's snapshots that expired more than SnapshotGrace ago and reports how many went.
func (s *Service) SweepSnapshots(ctx context.Context) (int64, error) {
	ctx, span := tracer.Start(ctx, "sheet.SweepSnapshots")
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return 0, err
	}
	span.SetAttributes(attribute.String("org_id", tc.OrgID.String()))

	n, err := s.snaps.SweepExpired(ctx, time.Now().UTC().Add(-SnapshotGrace))
	if err != nil {
		span.RecordError(err)
		return 0, s.unexpected(ctx, "sheet.SweepSnapshots: sweep expired", err, "org_id", tc.OrgID)
	}
	span.SetAttributes(attribute.Int64("sheet.snapshots_swept", n))
	return n, nil
}

func (s *Service) gatePublic(vis Visibility, slug string) error {
	if vis != VisibilityPublic {
		return nil
	}
	if s.caps.PublicSheetsEnabled() {
		return nil
	}
	return &PublicDisabledError{Slug: slug}
}

func (s *Service) loadScoped(ctx context.Context, span trace.Span, tc tenant.Context, id uuid.UUID, op string) (*Sheet, error) {
	sh, err := s.store.ByID(ctx, id)
	if err != nil {
		span.RecordError(err)
		if IsNotFoundError(err) {
			return nil, err
		}
		return nil, s.unexpected(ctx, op+": byID", err, "sheet_id", id)
	}
	if sh.OrgID != tc.OrgID || sh.ProjectID != tc.ProjectID {
		return nil, &NotFoundError{ID: id.String()}
	}
	return sh, nil
}
