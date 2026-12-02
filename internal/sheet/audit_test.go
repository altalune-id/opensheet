package sheet_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/testutil/fakes"
)

// SECURITY: each change to a sheet's write switch lands in the audit log with ids only, never the slug or tab name.
func TestAudit_SheetWritesSwitchRecorded(t *testing.T) {
	log := fakes.NewAudit(t)
	svc, _, _ := newSvcGoogle(t, fakes.NewSheet(), fakes.NewSheetSnapshots(), sheet.NewMemoryIdempotencyStore(), false, sheet.WithAudit(log.Recording))
	_, tc := tenantCtx(t)
	admin := fakes.BindRole(context.Background(), tc, "admin")

	sh, err := svc.Create(admin, sheet.CreateRequest{SpreadsheetID: uuid.New(), Tab: "Kamar", Slug: "prices", Visibility: sheet.VisibilityKey, Writable: true})
	if err != nil {
		t.Fatal(err)
	}
	off, on := false, true
	for _, w := range []*bool{&off, &off, &on} {
		if _, err := svc.Update(admin, sh.ID, sheet.UpdateInput{Writable: w}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Create(admin, sheet.CreateRequest{SpreadsheetID: uuid.New(), Tab: "Kamar", Slug: "read-only", Visibility: sheet.VisibilityKey}); err != nil {
		t.Fatal(err)
	}

	entries := log.Entries(t, tc.OrgID)
	var got []string
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		got = append(got, e.Action+"="+e.Detail["writable"])
		for _, v := range append([]string{e.TargetID}, e.Detail["writable"]) {
			if strings.Contains(v, "prices") || strings.Contains(v, "Kamar") {
				t.Errorf("%s carries the slug or tab", e.Action)
			}
		}
		if e.TargetID != sh.ID.String() || e.ProjectID != tc.ProjectID {
			t.Errorf("%s names %s in %s", e.Action, e.TargetID, e.ProjectID)
		}
	}
	want := "sheet.writes_changed=true,sheet.writes_changed=false,sheet.writes_changed=true"
	if strings.Join(got, ",") != want {
		t.Fatalf("got %v, want %s", got, want)
	}
}
