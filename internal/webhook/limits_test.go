package webhook_test

import (
	"io"
	"log/slog"
	"testing"

	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/events"
	"altalune.id/opensheet/internal/testutil/fakes"
	"altalune.id/opensheet/internal/webhook"
)

func TestWebhookCreate_ProjectWebhooksLimit(t *testing.T) {
	h := newHarness(t)
	lim := fakes.NewLimits()
	h.svc = webhook.NewService(h.store, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, h.sealer, h.outbox, h.slugs,
		webhook.WithLimits(limits.NewService(lim, config.ModeCloud), fakes.UnitOfWork))
	ctx, tc := svcCtx(t)
	for range 5 {
		if _, _, err := h.svc.Create(ctx, validURL, "", []events.Type{events.PostPublished}); err != nil {
			t.Fatal(err)
		}
	}
	_, _, err := h.svc.Create(ctx, validURL, "", []events.Type{events.PostPublished})
	if !limits.IsReachedError(err) {
		t.Fatalf("the sixth endpoint is past project.webhooks, got %T: %v", err, err)
	}
	if last := lim.Locked[len(lim.Locked)-1]; last[0] != (limits.Subject{Kind: limits.SubjectProject, ID: tc.ProjectID}) {
		t.Fatalf("Create locks the project, got %v", last)
	}
}
