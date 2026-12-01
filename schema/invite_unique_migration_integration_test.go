//go:build integration

package schema_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/testutil/pgtest"
	"altalune.id/opensheet/schema"
)

func TestInviteUniqueMigration_KeepsNewestPending_Postgres(t *testing.T) {
	h := pgtest.New(t)
	suffix := uniqueSuffix(t)
	prefix := "t" + suffix + "_"
	migDB := migrationRoleDB(t, h, "opensheet_invuniq_"+suffix, "BYPASSRLS")
	cfg := migrationConfig(prefix)
	require.NoError(t, schema.MigrateUp(t.Context(), migDB, cfg))
	require.NoError(t, schema.MigrateDownTo(t.Context(), migDB, cfg, 27))

	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	user, org, org2 := uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := migDB.ExecContext(t.Context(), q, args...)
		require.NoError(t, err)
	}
	exec("INSERT INTO public."+prefix+"users (id, email, name, avatar_url, is_admin, created_at, updated_at) VALUES ($1,$2,'','',true,$3,$3)", user, "u@x.co", t0)
	exec("INSERT INTO public."+prefix+"orgs (id, slug, name, created_by, created_at, updated_at) VALUES ($1,'acme','Acme',$2,$3,$3)", org, user, t0)
	exec("INSERT INTO public."+prefix+"orgs (id, slug, name, created_by, created_at, updated_at) VALUES ($1,'beta','Beta',$2,$3,$3)", org2, user, t0)
	insert := func(id, orgID uuid.UUID, email string, at time.Time, accepted *time.Time) {
		exec("INSERT INTO public."+prefix+"invites (id, org_id, email, role, token_hash, expires_at, accepted_at, invited_by, created_at) VALUES ($1,$2,$3,'member',$4,$5,$6,$7,$8)",
			id, orgID, email, id.String(), at.Add(time.Hour), accepted, user, at)
	}
	oldest, newest, accepted, otherOrg, other := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	insert(oldest, org, "dup@x.co", t0, nil)
	insert(newest, org, "DUP@x.co", t0.Add(time.Minute), nil)
	insert(accepted, org, "dup@x.co", t0.Add(-time.Hour), &t0)
	insert(otherOrg, org2, "dup@x.co", t0, nil)
	insert(other, org, "other@x.co", t0, nil)

	require.NoError(t, schema.MigrateUp(t.Context(), migDB, cfg))

	rows, err := migDB.QueryContext(t.Context(), "SELECT id FROM public."+prefix+"invites")
	require.NoError(t, err)
	var kept []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		require.NoError(t, rows.Scan(&id))
		kept = append(kept, id)
	}
	require.NoError(t, rows.Err())
	require.ElementsMatch(t, []uuid.UUID{accepted, newest, otherOrg, other}, kept, "the newest pending duplicate stays; accepted rows and other orgs are untouched")

	_, err = migDB.ExecContext(t.Context(), "INSERT INTO public."+prefix+"invites (id, org_id, email, role, token_hash, expires_at, invited_by, created_at) VALUES ($1,$2,'Dup@X.co','member','h',$3,$4,$3)",
		uuid.New(), org, t0, user)
	require.Error(t, err, "a second pending invite to the same address is refused")

	require.NoError(t, schema.MigrateDownTo(t.Context(), migDB, cfg, 27))
	require.NoError(t, schema.MigrateUp(t.Context(), migDB, cfg))
}
