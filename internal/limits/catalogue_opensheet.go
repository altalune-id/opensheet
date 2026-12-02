package limits

const (
	// ProjectSpreadsheets limits a project's registered spreadsheets.
	ProjectSpreadsheets Key = "project.spreadsheets"
	// ProjectSheets limits a project's published sheets.
	ProjectSheets Key = "project.sheets"
	// ProjectAPIKeys limits the API keys bound to one project.
	ProjectAPIKeys Key = "project.api_keys"
	// OrgAPIKeys limits an org's org-wide and personal API keys.
	OrgAPIKeys Key = "org.api_keys" //nolint:gosec // G101: a limit key name, not a credential
	// ProjectCredentials limits a project's Google credentials.
	ProjectCredentials Key = "project.credentials" //nolint:gosec // G101: a limit key name, not a credential
	// ProjectWebhooks limits a project's webhook endpoints.
	ProjectWebhooks Key = "project.webhooks"
	// OrgInvitesDaily limits the invites an org sends in any 24 hours, counted from its invite.sent audit events.
	OrgInvitesDaily Key = "org.invites_daily"
)

func appCatalogue() []Def {
	return []Def{
		{Key: ProjectSpreadsheets, Kind: Count, Subject: SubjectProject, Cloud: 10, SelfHosted: Unlimited, Hidden: true},
		{Key: ProjectSheets, Kind: Count, Subject: SubjectProject, Cloud: 25, SelfHosted: Unlimited, Hidden: true},
		{Key: ProjectAPIKeys, Kind: Count, Subject: SubjectProject, Cloud: 20, SelfHosted: Unlimited, Hidden: true},
		{Key: OrgAPIKeys, Kind: Count, Subject: SubjectOrg, Cloud: 20, SelfHosted: Unlimited, Hidden: true},
		{Key: ProjectCredentials, Kind: Count, Subject: SubjectProject, Cloud: 10, SelfHosted: Unlimited, Hidden: true},
		{Key: ProjectWebhooks, Kind: Count, Subject: SubjectProject, Cloud: 5, SelfHosted: Unlimited, Hidden: true},
		{Key: OrgInvitesDaily, Kind: Metered, Subject: SubjectOrg, Cloud: 20, SelfHosted: Unlimited, Hidden: true},
	}
}

func appMessageKey(key Key) string {
	switch key {
	case ProjectSpreadsheets:
		return "project_spreadsheets"
	case ProjectSheets:
		return "project_sheets"
	case ProjectAPIKeys:
		return "project_api_keys"
	case OrgAPIKeys:
		return "org_api_keys"
	case ProjectCredentials:
		return "project_credentials"
	case OrgInvitesDaily:
		return "org_invites_daily"
	default:
		return "project_webhooks"
	}
}
