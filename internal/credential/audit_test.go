package credential_test

import (
	"strings"
	"testing"

	"golang.org/x/oauth2"

	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/testutil/fakes"
)

// SECURITY: credential events carry the credential's id and kind only, never the Google account email, the service account email or the name, since staff read Activity.
func TestAudit_CredentialEventHasNoGoogleEmail(t *testing.T) {
	log := fakes.NewAudit(t)
	f := newConnect(t, tokenResponse{}, func(f *connectFixture, _ *oauth2.Config) {
		f.options = append(f.options, credential.WithConnectAudit(log.Recording))
	})
	tc := scope(t)
	connected, err := f.workflow.Complete(t.Context(), "auth-code", f.start(t, tc), tc.UserID)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}

	ctx, stc := tenantCtx(t)
	svc, _ := newSvc(t, fakes.NewCredential(), testSealer(t), credential.WithAudit(log.Recording),
		credential.WithLimits(limits.NewService(fakes.NewLimits(), config.ModeCloud), log.UoW))
	uploaded, err := svc.UploadServiceAccount(ctx, "Payroll reader", []byte(serviceAccountJSON))
	if err != nil {
		t.Fatalf("UploadServiceAccount: %v", err)
	}
	if err := svc.Delete(ctx, uploaded.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	check := func(entries []audit.Entry, want ...string) {
		t.Helper()
		var got []string
		for _, e := range entries {
			got = append(got, e.Action)
			for _, s := range append([]string{e.TargetID, e.Reason}, mapValues(e.Detail)...) {
				for _, secret := range []string{testAccountEmail, "reader@opensheet-test.iam.gserviceaccount.com", "Payroll"} {
					if strings.Contains(s, secret) {
						t.Errorf("%s carries %q", e.Action, secret)
					}
				}
			}
			if e.TargetKind != "credential" || e.Detail["kind"] == "" {
				t.Errorf("%s: target %q kind %q", e.Action, e.TargetKind, e.Detail["kind"])
			}
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("actions = %v, want %v", got, want)
		}
	}
	check(log.Entries(t, tc.OrgID), "credential.connected")
	if connected.ID.String() != log.Entries(t, tc.OrgID)[0].TargetID {
		t.Error("the connect event names the credential")
	}
	check(log.Entries(t, stc.OrgID), "credential.deleted", "credential.uploaded")
}

func mapValues(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// SECURITY: every Google call needs a token source, so refusing it during a support visit refuses every Google call, before any token is minted.
func TestSupport_TokenSourceRefused(t *testing.T) {
	ctx, tc := tenantCtx(t)
	svc, _ := newSvc(t, fakes.NewCredential(), testSealer(t))
	c, err := svc.UploadServiceAccount(ctx, "reader", []byte(serviceAccountJSON))
	if err != nil {
		t.Fatal(err)
	}
	tc.ReadOnly = true
	_, err = svc.TokenSourceFor(tenant.Into(ctx, tc), c.ID, "scope")
	if !authz.IsSupportHiddenError(err) {
		t.Fatalf("want *authz.SupportHiddenError, got %T: %v", err, err)
	}
	got, err := svc.ByID(tenant.Into(ctx, tc), c.ID)
	if err != nil || got.Name != "" || got.GoogleAccountEmail != "" {
		t.Fatalf("ByID during a visit: %+v, %v", got, err)
	}
}
