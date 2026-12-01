package templates

const brandIcon = "opensheet-mark-16.svg"

type navItem struct {
	Key      string
	Path     string
	Icon     string
	LabelKey string
	Org      bool
	Personal bool
}

type navGroup struct {
	LabelKey  string
	Collapsed bool
	Items     []navItem
}

//i18n:use nav.overview
//i18n:use nav.credentials
//i18n:use nav.spreadsheets
//i18n:use nav.sheets
//i18n:use nav.group_data
//i18n:use nav.group_developers
//i18n:use nav.developers
//i18n:use nav.apikeys
//i18n:use nav.project_settings
func projectNav() []navGroup {
	return []navGroup{
		{Items: []navItem{{Key: "overview", Path: "/overview", Icon: "layout-dashboard", LabelKey: "nav.overview"}}},
		{LabelKey: "nav.group_data", Items: []navItem{
			{Key: "credentials", Path: "/credentials", Icon: "shield", LabelKey: "nav.credentials"},
			{Key: "spreadsheets", Path: "/spreadsheets", Icon: "file-spreadsheet", LabelKey: "nav.spreadsheets"},
			{Key: "sheets", Path: "/sheets", Icon: "table-2", LabelKey: "nav.sheets"},
		}},
		{LabelKey: "nav.group_developers", Collapsed: true, Items: []navItem{
			{Key: "developers", Path: "/developers", Icon: "code", LabelKey: "nav.developers"},
			{Key: "apikeys", Path: "/apikeys", Icon: "key", LabelKey: "nav.apikeys"},
		}},
		{Items: []navItem{{Key: "project_settings", Path: "/settings", Icon: "settings", LabelKey: "nav.project_settings"}}},
	}
}

//i18n:use nav.projects
//i18n:use nav.members
//i18n:use nav.invites
//i18n:use nav.roles
//i18n:use nav.activity
func orgNav(canManageMembers bool) []navItem {
	items := []navItem{
		{Key: "overview", Path: "", Icon: "layout-dashboard", LabelKey: "nav.overview"},
		{Key: "projects", Path: "/projects", Icon: "folder", LabelKey: "nav.projects"},
		{Key: "members", Path: "/members", Icon: "users", LabelKey: "nav.members"},
	}
	if canManageMembers {
		items = append(items,
			navItem{Key: "invites", Path: "/invites", Icon: "mail", LabelKey: "nav.invites"},
			navItem{Key: "roles", Path: "/roles", Icon: "list-checks", LabelKey: "nav.roles"},
			navItem{Key: "activity", Path: "/activity", Icon: "clock", LabelKey: "nav.activity"},
		)
	}
	return append(items, navItem{Key: "apikeys", Path: "/apikeys", Icon: "key", LabelKey: "nav.apikeys"})
}

//i18n:use nav.organization
//i18n:use nav.settings
func projectFooterNav() []navItem {
	return []navItem{
		{Key: "organization", Icon: "building-2", LabelKey: "nav.organization", Org: true},
		{Key: "settings", Path: "/settings/tokens", Icon: "settings", LabelKey: "nav.settings", Personal: true},
	}
}
