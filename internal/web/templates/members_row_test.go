package templates

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMembersRow_IdentityWrapsAboveControlsAndAccessSpansTheRow(t *testing.T) {
	v := MembersView{OrgSlug: "acme", CanManage: true, GrantableRoles: []RoleOption{{Value: "member"}}, Members: []MemberRow{{
		UserID: "u1", Email: "ali@example.com", Name: "Ali", Role: "member", RoleValue: "member",
		RoleEditable: true, Removable: true, Grant: &GrantView{All: true},
	}}}
	html := render(t, MembersPage(uiData(), v))

	require.Regexp(t, `<li class="group/access [^"]*">`, html, "the row owns the owner-hides-access group")
	require.Regexp(t, `<div class="flex min-w-0 flex-1 basis-full items-start gap-3 sm:basis-auto">`, html, "identity takes the full row on phones so controls wrap below it")
	details := regexp.MustCompile(`<details[^>]*class="[^"]*"`).FindString(html)
	require.Contains(t, details, "basis-full", "access details is its own full-width row")
	require.Regexp(t, `</form></div><details`, html, "access sits directly in the row, after the controls, not inside them")
}
