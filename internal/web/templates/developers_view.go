package templates

// DevSheetOption is one sheet in the Developers page picker.
type DevSheetOption struct {
	Slug     string
	Name     string
	Public   bool
	Selected bool
}

// DevelopersView is the Developers page: code samples for one of the project's sheets.
type DevelopersView struct {
	ProjectSlug   string
	HasUsableKey  bool
	CanCreateKeys bool
	Sheets        []DevSheetOption
	Selected      string
	SelectedName  string
	URL           string
	Public        bool
	Writable      bool
	Read          []Snippet
	Query         []Snippet
	Write         []Snippet
	MCPURL        string
}
