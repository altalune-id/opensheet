package fakes

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/schema"
)

// Audit is a real audit log on a throwaway SQLite file, for service tests whose stores are fakes; pass UoW wherever the service takes a unit of work.
type Audit struct {
	Recording audit.Recording
	UoW       tenant.UnitOfWork
	rec       *audit.Recorder
}

// NewAudit migrates a SQLite file under t.TempDir and records into it.
func NewAudit(t testing.TB) *Audit {
	t.Helper()
	cfg := config.Defaults()
	dbCfg := db.DBConfig{Driver: db.DriverSQLite, DSN: filepath.Join(t.TempDir(), "audit.db"), TablePrefix: cfg.DB.TablePrefix}
	pool, err := db.OpenPool(context.Background(), dbCfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	if err := schema.MigrateUp(context.Background(), pool.W, cfg); err != nil {
		t.Fatal(err)
	}
	uow := tenant.NewUnitOfWork(dbCfg, pool, nil)
	rec := audit.NewRecorder(dbCfg, pool, nil)
	return &Audit{Recording: audit.Recording{UoW: uow, Rec: rec}, UoW: uow, rec: rec}
}

// Entries returns orgID's entries, newest first.
func (a *Audit) Entries(t testing.TB, orgID uuid.UUID) []audit.Entry {
	t.Helper()
	ctx := tenant.Into(context.Background(), tenant.Context{OrgID: orgID})
	ctx = session.PrincipalInto(ctx, session.Principal{UserID: uuid.New(), Source: session.SourceOIDC, Held: []string{string(authz.MembersWrite)},
		HeldOrgID: orgID, Member: session.Grant{OrgID: orgID, All: true}})
	out, err := a.rec.List(ctx, audit.Filter{Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Recorder returns the recorder behind Recording, for a service that also reads the log.
func (a *Audit) Recorder() *audit.Recorder { return a.rec }
