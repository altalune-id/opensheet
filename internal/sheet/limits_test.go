package sheet_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/testutil/fakes"
)

func limitedSheets(t *testing.T, store sheet.Store, lim *fakes.Limits) (*sheet.Service, *fakeSheets) {
	t.Helper()
	svc, google, _ := newSvcGoogle(t, store, fakes.NewSheetSnapshots(), sheet.NewMemoryIdempotencyStore(), false,
		sheet.WithLimits(limits.NewService(lim, config.ModeCloud), fakes.UnitOfWork))
	return svc, google
}

func TestSheetCreate_LimitRefusedBeforeGoogleCall(t *testing.T) {
	store := fakes.NewSheet()
	lim := fakes.NewLimits()
	svc, google := limitedSheets(t, store, lim)
	ctx, tc := tenantCtx(t)
	require := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	require(lim.SetOverride(ctx, limits.Subject{Kind: limits.SubjectProject, ID: tc.ProjectID}, limits.ProjectSheets, 2, uuid.Nil))
	spID := uuid.New()
	for i := range 2 {
		_, err := svc.Create(ctx, sheet.CreateRequest{SpreadsheetID: spID, Tab: "T", Slug: fmt.Sprintf("s%d", i), Visibility: sheet.VisibilityKey})
		require(err)
	}
	rowsBefore, metaBefore := google.counts()

	_, err := svc.Create(ctx, sheet.CreateRequest{SpreadsheetID: spID, Tab: "T", Slug: "s3", Visibility: sheet.VisibilityKey})
	if re, ok := errors.AsType[*limits.ReachedError](err); !ok || re.Key != limits.ProjectSheets || re.Max != 2 {
		t.Fatalf("want project.sheets at 2, got %T: %v", err, err)
	}
	if rows, meta := google.counts(); rows != rowsBefore || meta != metaBefore {
		t.Fatal("a refused create calls Google zero times")
	}
	_, err = svc.PublishTab(ctx, spID, "T", "s4")
	if !limits.IsReachedError(err) {
		t.Fatalf("PublishTab is held to the same limit, got %v", err)
	}
	if err := svc.PublishAllowed(ctx, 1); !limits.IsReachedError(err) {
		t.Fatalf("PublishAllowed reads the refusal, got %v", err)
	}
	last := lim.Locked[len(lim.Locked)-1]
	if len(last) != 1 || last[0] != (limits.Subject{Kind: limits.SubjectProject, ID: tc.ProjectID}) {
		t.Fatalf("Create locks the project, got %v", last)
	}
}

func TestSheetPublishTab_ExistingSlugNotCounted(t *testing.T) {
	store := fakes.NewSheet()
	lim := fakes.NewLimits()
	svc, _ := limitedSheets(t, store, lim)
	ctx, tc := tenantCtx(t)
	if err := lim.SetOverride(ctx, limits.Subject{Kind: limits.SubjectProject, ID: tc.ProjectID}, limits.ProjectSheets, 1, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	spID := uuid.New()
	if _, err := svc.PublishTab(ctx, spID, "T", "wallets"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PublishTab(ctx, spID, "T", "wallets"); err != nil {
		t.Fatalf("a resumed publish returns the existing sheet at the limit: %v", err)
	}
}
