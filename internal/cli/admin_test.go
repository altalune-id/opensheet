package cli

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"altalune.id/opensheet/internal/limits"
)

func runAdmin(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := NewRootCmd(stubServerBoot, stubClientBoot)
	out := &bytes.Buffer{}
	root.SetOut(out)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs(args)
	err := root.ExecuteContext(context.Background())
	return out.String(), err
}

func migratedAdminDB(t *testing.T) *sql.DB {
	t.Helper()
	setSelfhostedEnv(t)
	if _, err := runAdmin(t, "migrate", "up"); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	conn, err := sql.Open("sqlite", os.Getenv("OPENSHEET_DB_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func seedAdminOrg(t *testing.T, conn *sql.DB, slug string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := conn.Exec("INSERT INTO opensheet_orgs (id, slug, name, created_by, created_at, updated_at, system) VALUES (?, ?, ?, ?, ?, ?, 0)",
		id.String(), slug, slug, uuid.NewString(), now, now); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestAdminLimitsCLI_SetAndUnset(t *testing.T) {
	conn := migratedAdminDB(t)
	orgID := seedAdminOrg(t, conn, "acme")

	if _, err := runAdmin(t, "admin", "limits", "set", "org.projects", "7"); err != nil {
		t.Fatalf("set plan row: %v", err)
	}
	if _, err := runAdmin(t, "admin", "limits", "set", "org.projects", "unlimited", "--org", "acme"); err != nil {
		t.Fatalf("set override: %v", err)
	}
	out, err := runAdmin(t, "admin", "limits", "list")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"project.sheets\tproject\tunlimited", "first\torg.projects\t7", "org\t" + orgID.String() + "\torg.projects\tunlimited"} {
		if !strings.Contains(out, want) {
			t.Errorf("list output misses %q:\n%s", want, out)
		}
	}
	var value sql.NullInt64
	if err := conn.QueryRow("SELECT value FROM opensheet_limit_overrides WHERE subject_id = ?", orgID.String()).Scan(&value); err != nil {
		t.Fatal(err)
	}
	if value.Valid {
		t.Fatalf("unlimited must store NULL, got %d", value.Int64)
	}

	if _, err := runAdmin(t, "admin", "limits", "unset", "org.projects", "--org", "acme"); err != nil {
		t.Fatalf("unset override: %v", err)
	}
	if err := conn.QueryRow("SELECT value FROM opensheet_limit_overrides WHERE subject_id = ?", orgID.String()).Scan(&value); err != sql.ErrNoRows {
		t.Fatalf("unset must delete the override, got %v", err)
	}
	if _, err := runAdmin(t, "admin", "limits", "unset", "org.projects"); err != nil {
		t.Fatalf("unset plan row: %v", err)
	}
	var n int
	if err := conn.QueryRow("SELECT count(*) FROM opensheet_plan_limits").Scan(&n); err != nil || n != 0 {
		t.Fatalf("unset must delete the plan row, have %d (%v)", n, err)
	}
}

func TestAdminLimitsCLI_RefusesUnknownKeyAndWrongSubject(t *testing.T) {
	migratedAdminDB(t)
	if _, err := runAdmin(t, "admin", "limits", "set", "org.nope", "3"); !limits.IsUnknownKeyError(err) {
		t.Fatalf("want *limits.UnknownKeyError, got %T: %v", err, err)
	}
	if _, err := runAdmin(t, "admin", "limits", "set", "org.projects", "3", "--user", "someone@example.com"); !limits.IsSubjectMismatchError(err) {
		t.Fatalf("an org key on a user subject must be refused, got %T: %v", err, err)
	}
	if _, err := runAdmin(t, "admin", "limits", "set", "project.sheets", "3", "--project", uuid.NewString()); !IsUnknownProjectError(err) {
		t.Fatalf("an unknown project id must be refused, got %T: %v", err, err)
	}
	if _, err := runAdmin(t, "admin", "limits", "set", "org.projects", "-1"); err == nil {
		t.Fatal("a negative value must be refused")
	}
}

func TestErrorLine_LimitReachedCarriesCodeAndMessage(t *testing.T) {
	err := &limits.ReachedError{Key: limits.OrgProjects, Max: 3, Name: "Acme", Reason: limits.ReasonLimit}
	got := ErrorLine(err)
	if !strings.HasPrefix(got, "LIM001: ") || !strings.Contains(got, "Acme can have 3 projects") {
		t.Fatalf("got %q", got)
	}
	if ErrorLine(errPlain) != "plain" {
		t.Fatal("a non-app error prints its text")
	}
}

var errPlain = errorString("plain")

type errorString string

func (e errorString) Error() string { return string(e) }

func TestExitCodeFor_LimitReached(t *testing.T) {
	err := &limits.ReachedError{Key: limits.OrgProjects, Max: 3}
	if got := ExitCodeFor(err); got != ExitLimitReached {
		t.Fatalf("a limit refusal must exit %d, got %d", ExitLimitReached, got)
	}
}

// SECURITY: an operator's limit change lands in the system org's audit log, attributed to the system.
func TestAdminLimitsCLI_RecordsInSystemOrg(t *testing.T) {
	conn := migratedAdminDB(t)
	sysID := uuid.New()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := conn.Exec("INSERT INTO opensheet_orgs (id, slug, name, created_by, created_at, updated_at, system) VALUES (?, 'system', 'System', ?, ?, ?, 1)",
		sysID.String(), uuid.NewString(), now, now); err != nil {
		t.Fatal(err)
	}
	seedAdminOrg(t, conn, "acme")
	if _, err := runAdmin(t, "admin", "limits", "set", "org.projects", "9", "--org", "acme"); err != nil {
		t.Fatalf("set override: %v", err)
	}
	if _, err := runAdmin(t, "admin", "limits", "unset", "org.projects"); err != nil {
		t.Fatalf("unset plan row: %v", err)
	}
	rows, err := conn.Query("SELECT org_id, actor_kind, action FROM opensheet_audit_events ORDER BY occurred_at")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var got []string
	for rows.Next() {
		var org, kind, action string
		if err := rows.Scan(&org, &kind, &action); err != nil {
			t.Fatal(err)
		}
		if org != sysID.String() || kind != "system" {
			t.Errorf("%s recorded under org %s by %s, want the system org by system", action, org, kind)
		}
		got = append(got, action)
	}
	if strings.Join(got, ",") != "limit.override_set,limit.plan_cleared" {
		t.Fatalf("audit actions = %v", got)
	}
}
