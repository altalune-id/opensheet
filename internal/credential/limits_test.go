package credential_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"golang.org/x/oauth2"

	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/testutil/fakes"
)

func oneCredentialLimit(t *testing.T, tc tenant.Context) *fakes.Limits {
	t.Helper()
	lim := fakes.NewLimits()
	if err := lim.SetOverride(context.Background(), limits.Subject{Kind: limits.SubjectProject, ID: tc.ProjectID}, limits.ProjectCredentials, 1, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	return lim
}

func TestUploadServiceAccount_ProjectCredentialsLimit(t *testing.T) {
	ctx, tc := tenantCtx(t)
	lim := oneCredentialLimit(t, tc)
	svc, _ := newSvc(t, fakes.NewCredential(), testSealer(t), credential.WithLimits(limits.NewService(lim, config.ModeCloud), fakes.UnitOfWork))

	if _, err := svc.UploadServiceAccount(ctx, "one", []byte(serviceAccountJSON)); err != nil {
		t.Fatal(err)
	}
	if err := svc.CreateAllowed(ctx); !limits.IsReachedError(err) {
		t.Fatalf("CreateAllowed reads the refusal, got %v", err)
	}
	_, err := svc.UploadServiceAccount(ctx, "two", []byte(serviceAccountJSON))
	if !limits.IsReachedError(err) {
		t.Fatalf("want *limits.ReachedError, got %T: %v", err, err)
	}
	if last := lim.Locked[len(lim.Locked)-1]; last[0] != (limits.Subject{Kind: limits.SubjectProject, ID: tc.ProjectID}) {
		t.Fatalf("upload locks the project, got %v", last)
	}
}

func withConnectLimits(lim *fakes.Limits) func(*connectFixture, *oauth2.Config) {
	return func(f *connectFixture, _ *oauth2.Config) {
		f.options = append(f.options, credential.WithConnectLimits(limits.NewService(lim, config.ModeCloud), fakes.UnitOfWork))
	}
}

func TestConnect_CompleteNewRefusedRotateAllowed(t *testing.T) {
	tc := scope(t)
	lim := oneCredentialLimit(t, tc)
	f := newConnect(t, tokenResponse{}, withConnectLimits(lim))
	state := f.start(t, tc)
	other := seeded(t, tc)
	other.GoogleAccountEmail = "other@example.com"
	if err := f.store.Save(tenant.Into(t.Context(), tc), other); err != nil {
		t.Fatal(err)
	}
	if _, err := f.workflow.Complete(t.Context(), "auth-code", state, tc.UserID); !limits.IsReachedError(err) {
		t.Fatalf("a new credential past the limit is refused, got %v", err)
	}

	g := newConnect(t, tokenResponse{}, withConnectLimits(lim))
	if err := g.store.Save(tenant.Into(t.Context(), tc), seeded(t, tc)); err != nil {
		t.Fatal(err)
	}
	if _, err := g.workflow.Complete(t.Context(), "auth-code", g.start(t, tc), tc.UserID); err != nil {
		t.Fatalf("reconnecting the same account rotates and is not a create: %v", err)
	}
}
