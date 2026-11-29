package handlers

import (
	"embed"
	"encoding/json"
	"net/http"
	"strings"
	"text/template"

	"altalune.id/opensheet/internal/web/templates"
)

const (
	snippetWriteBody = `{"column":"value"}`
	snippetBatchBody = `[{"column":"value"}]`
	snippetRowID     = "$ROW_ID"
)

//go:embed snippets/*.tmpl
var snippetFS embed.FS

//nolint:gochecknoglobals // parsed once from embedded files.
var snippetTemplates = template.Must(template.New("").Funcs(template.FuncMap{
	"shq": shellQuote,
	"lit": jsonLiteral,
}).ParseFS(snippetFS, "snippets/*.tmpl"))

//nolint:gochecknoglobals // immutable language table.
var snippetLangs = []struct{ lang, label, file string }{
	{"curl", "curl", "curl.tmpl"},
	{"js", "JavaScript", "js.tmpl"},
	{"python", "Python", "python.tmpl"},
}

type snippetInput struct {
	URL    string
	Method string
	Body   string
	Public bool
	Key    string
}

type snippetData struct {
	snippetInput
	Auth bool
}

func snippetsFor(in snippetInput) []templates.Snippet {
	out := make([]templates.Snippet, 0, len(snippetLangs))
	for _, l := range snippetLangs {
		code := renderSnippet(l.file, in)
		out = append(out, templates.Snippet{Lang: l.lang, Label: l.label, Code: code, Display: code})
	}
	return out
}

// SECURITY: Display shows the key masked; Code keeps it whole for the copy button only.
func maskedSnippetsFor(in snippetInput) []templates.Snippet {
	out := snippetsFor(in)
	masked := in
	masked.Key = maskKey(in.Key)
	for i, l := range snippetLangs {
		out[i].Display = renderSnippet(l.file, masked)
	}
	return out
}

func maskKey(key string) string {
	if len(key) <= 8 {
		return "…"
	}
	return key[:4] + "…" + key[len(key)-4:]
}

func curlFor(in snippetInput) string { return renderSnippet(snippetLangs[0].file, in) }

func renderSnippet(file string, in snippetInput) string {
	var b strings.Builder
	if err := snippetTemplates.ExecuteTemplate(&b, file, snippetData{snippetInput: in, Auth: !in.Public || in.Method != http.MethodGet}); err != nil {
		panic("snippet " + file + ": " + err.Error())
	}
	return strings.TrimRight(b.String(), "\n")
}

func shellQuote(s string) string {
	parts := strings.Split(s, snippetRowID)
	for i, p := range parts {
		if p != "" || len(parts) == 1 {
			parts[i] = "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
		}
	}
	return strings.Join(parts, `"`+snippetRowID+`"`)
}

func jsonLiteral(s string) (string, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return "", err
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}

func endpointCurl(public bool) func(method, url string) string {
	return func(method, url string) string {
		in := snippetInput{URL: url, Method: method, Public: public}
		switch {
		case strings.HasSuffix(url, "/rows/batch"):
			in.Body = snippetBatchBody
		case method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch:
			in.Body = snippetWriteBody
		}
		return curlFor(in)
	}
}
