package project_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/testutil/fakes"
)

func TestProjectCreate_LimitRefusesFourth(t *testing.T) {
	orgID := uuid.New()
	store := fakes.NewProject()
	lim := fakes.NewLimits()
	lim.SetOrgName(orgID, "Acme")
	svc := project.NewService(store, discardLog(), failOnUnexpected(t), fakes.UnitOfWork,
		project.WithLimits(limits.NewService(lim, config.ModeCloud)))
	ctx := tenantCtx(orgID, uuid.New())

	for _, slug := range []string{"one", "two", "three"} {
		if _, err := svc.Create(ctx, orgID, slug, slug); err != nil {
			t.Fatalf("%s: %v", slug, err)
		}
	}
	if err := svc.CreateAllowed(ctx, orgID); !limits.IsReachedError(err) {
		t.Fatalf("the console reads the refusal before the form, got %v", err)
	}
	_, err := svc.Create(ctx, orgID, "four", "Four")
	re, ok := errors.AsType[*limits.ReachedError](err)
	if !ok || re.Key != limits.OrgProjects || re.Max != 3 || re.Name != "Acme" {
		t.Fatalf("want org.projects at 3 naming Acme, got %T: %v", err, err)
	}
	if list, _ := store.List(ctx, orgID); len(list) != 3 {
		t.Fatalf("a refused create saves nothing, have %d", len(list))
	}
	last := lim.Locked[len(lim.Locked)-1]
	if len(last) != 1 || last[0] != (limits.Subject{Kind: limits.SubjectOrg, ID: orgID}) {
		t.Fatalf("Create locks the org, got %v", last)
	}
}
