package schema

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"altalune.id/opensheet/internal/platform/config"
)

func TestInviteUniqueMigration_KeepsNewestPending_SQLite(t *testing.T) {
	dsn := "file:" + filepath.Join(t.TempDir(), "m.db") + "?_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	cfg := config.Defaults()
	if err := MigrateUp(ctx, db, cfg); err != nil {
		t.Fatalf("MigrateUp: %v", err)
	}
	if err := MigrateDownTo(ctx, db, cfg, 23); err != nil {
		t.Fatalf("MigrateDownTo: %v", err)
	}
	exec := func(q string, args ...any) error {
		_, err := db.ExecContext(ctx, q, args...)
		return err
	}
	const ts = "2026-01-01T00:00:00Z"
	for _, q := range []string{
		`INSERT INTO opensheet_users (id, email, name, avatar_url, is_admin, created_at, updated_at) VALUES ('u1', 'u1@x.co', '', '', 0, '` + ts + `', '` + ts + `')`,
		`INSERT INTO opensheet_orgs (id, slug, name, created_by, created_at, updated_at) VALUES ('o1', 'o1', 'O', 'u1', '` + ts + `', '` + ts + `')`,
		`INSERT INTO opensheet_orgs (id, slug, name, created_by, created_at, updated_at) VALUES ('o2', 'o2', 'O', 'u1', '` + ts + `', '` + ts + `')`,
	} {
		if err := exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	insert := func(id, org, email, created string, accepted any) error {
		return exec(`INSERT INTO opensheet_invites (id, org_id, email, role, token_hash, expires_at, accepted_at, invited_by, created_at)
			VALUES (?, ?, ?, 'member', ?, '2026-02-01T00:00:00Z', ?, 'u1', ?)`, id, org, email, "h-"+id, accepted, created)
	}
	for _, row := range []struct {
		id, org, email, created string
		accepted                any
	}{
		{"oldest", "o1", "dup@x.co", "2026-01-01T00:00:00Z", nil},
		{"newest", "o1", "DUP@x.co", "2026-01-02T00:00:00Z", nil},
		{"accepted", "o1", "dup@x.co", "2025-12-01T00:00:00Z", ts},
		{"other-org", "o2", "dup@x.co", "2026-01-01T00:00:00Z", nil},
		{"other", "o1", "other@x.co", "2026-01-01T00:00:00Z", nil},
	} {
		if err := insert(row.id, row.org, row.email, row.created, row.accepted); err != nil {
			t.Fatalf("seed %s: %v", row.id, err)
		}
	}

	if err := MigrateUp(ctx, db, cfg); err != nil {
		t.Fatalf("MigrateUp: %v", err)
	}
	rows, err := db.QueryContext(ctx, `SELECT id FROM opensheet_invites ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		kept = append(kept, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []string{"accepted", "newest", "other", "other-org"}
	if len(kept) != len(want) {
		t.Fatalf("kept = %v, want %v", kept, want)
	}
	for i := range want {
		if kept[i] != want[i] {
			t.Fatalf("kept = %v, want %v", kept, want)
		}
	}
	if err := insert("second", "o1", "Dup@X.co", "2026-01-03T00:00:00Z", nil); err == nil {
		t.Fatal("a second pending invite to the same address in one org must be refused")
	}
	if err := insert("accepted-2", "o1", "dup@x.co", "2026-01-03T00:00:00Z", ts); err != nil {
		t.Fatalf("an accepted invite is not pending: %v", err)
	}
}
