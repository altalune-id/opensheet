package templates

import (
	"slices"
	"testing"
)

func TestNav_DevelopersGroupCollapsed(t *testing.T) {
	var dev *navGroup
	groups := projectNav()
	for i := range groups {
		if groups[i].LabelKey == "nav.group_developers" {
			dev = &groups[i]
		}
	}
	if dev == nil {
		t.Fatal("project nav has no Developers group")
	}
	if !dev.Collapsed {
		t.Error("Developers group must render collapsed")
	}
	keys := make([]string, 0, len(dev.Items))
	for _, it := range dev.Items {
		keys = append(keys, it.Key)
	}
	if !slices.Contains(keys, "apikeys") {
		t.Errorf("Developers group keys = %v, want apikeys", keys)
	}
	for _, g := range groups {
		if g.Collapsed && g.LabelKey != "nav.group_developers" {
			t.Errorf("group %q is collapsed; only Developers may be", g.LabelKey)
		}
	}
}

func TestNav_OrgEntriesGatedForMembers(t *testing.T) {
	keys := func(items []navItem) []string {
		out := make([]string, 0, len(items))
		for _, it := range items {
			out = append(out, it.Key)
		}
		return out
	}
	manager := keys(orgNav(true))
	want := []string{"overview", "projects", "members", "invites", "roles", "apikeys"}
	if !slices.Equal(manager, want) {
		t.Errorf("manager org nav = %v, want %v", manager, want)
	}
	member := keys(orgNav(false))
	for _, k := range []string{"invites", "roles"} {
		if slices.Contains(member, k) {
			t.Errorf("member org nav lists %q", k)
		}
	}
}
