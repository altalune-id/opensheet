// Package legal ships the Terms of Service and Privacy Policy as embedded markdown, parsed to HTML once at process start.
package legal

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	stdhtml "html"
	"strings"
	"sync"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"gopkg.in/yaml.v3"
)

//go:embed content/terms.md content/privacy.md
var contentFS embed.FS

// Document is a parsed legal document ready for rendering.
type Document struct {
	Slug      string
	Title     string
	HTML      string
	UpdatedAt time.Time
	Summary   []string
	TOC       []Heading
	bare      variant
}

// Heading is one table-of-contents entry: an h2 and its anchor id.
type Heading struct {
	ID   string
	Text string
}

type variant struct {
	html    string
	summary []string
	toc     []Heading
}

const contactToken = "%CONTACT%"

// WithContact returns a copy of d with each contact mention naming email; a blank email drops every line that names a contact.
func (d *Document) WithContact(email string) *Document {
	out := *d
	e := strings.TrimSpace(email)
	if e == "" {
		out.HTML, out.Summary, out.TOC = d.bare.html, d.bare.summary, d.bare.toc
		return &out
	}
	esc := stdhtml.EscapeString(e)
	out.HTML = strings.ReplaceAll(d.HTML, contactToken, `<a class="link" href="mailto:`+esc+`">`+esc+`</a>`)
	out.Summary = make([]string, len(d.Summary))
	for i, s := range d.Summary {
		out.Summary[i] = strings.ReplaceAll(s, contactToken, e)
	}
	return &out
}

// TermsSlug identifies the Terms of Service document.
const TermsSlug = "terms"

// PrivacySlug identifies the Privacy Policy document.
const PrivacySlug = "privacy"

var docs = sync.OnceValues(loadAll) //nolint:gochecknoglobals // sync.OnceValues memoized cache — package-scoped by design.

// Terms returns the Terms of Service document.
func Terms() (*Document, error) {
	m, err := docs()
	if err != nil {
		return nil, err
	}
	return m[TermsSlug], nil
}

// Privacy returns the Privacy Policy document.
func Privacy() (*Document, error) {
	m, err := docs()
	if err != nil {
		return nil, err
	}
	return m[PrivacySlug], nil
}

// BySlug returns the document for slug, or an error when no document has it.
func BySlug(slug string) (*Document, error) {
	m, err := docs()
	if err != nil {
		return nil, err
	}
	d, ok := m[slug]
	if !ok {
		return nil, fmt.Errorf("legal: unknown slug %q", slug)
	}
	return d, nil
}

func loadAll() (map[string]*Document, error) {
	out := make(map[string]*Document, 2)
	for slug, path := range map[string]string{
		TermsSlug:   "content/terms.md",
		PrivacySlug: "content/privacy.md",
	} {
		raw, err := contentFS.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("legal: read %s: %w", path, err)
		}
		d, err := parse(slug, raw)
		if err != nil {
			return nil, fmt.Errorf("legal: %s: %w", path, err)
		}
		out[slug] = d
	}
	return out, nil
}

func parse(slug string, raw []byte) (*Document, error) {
	meta, body, err := splitFrontmatter(raw)
	if err != nil {
		return nil, fmt.Errorf("parse frontmatter: %w", err)
	}
	full, err := render(body)
	if err != nil {
		return nil, err
	}
	bare, err := render(withoutContact(body))
	if err != nil {
		return nil, err
	}
	full.summary = meta.Summary
	for _, s := range meta.Summary {
		if !strings.Contains(s, contactToken) {
			bare.summary = append(bare.summary, s)
		}
	}
	return &Document{
		Slug:      slug,
		Title:     meta.Title,
		HTML:      full.html,
		UpdatedAt: meta.Updated,
		Summary:   full.summary,
		TOC:       full.toc,
		bare:      bare,
	}, nil
}

func render(body []byte) (variant, error) {
	md := goldmark.New(
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(html.WithUnsafe()),
	)
	doc := md.Parser().Parse(text.NewReader(body))
	var toc []Heading
	err := ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		h, ok := n.(*ast.Heading)
		if !entering || !ok || h.Level != 2 {
			return ast.WalkContinue, nil
		}
		id, _ := h.AttributeString("id")
		idBytes, _ := id.([]byte)
		toc = append(toc, Heading{ID: string(idBytes), Text: plainText(h, body)})
		return ast.WalkSkipChildren, nil
	})
	if err != nil {
		return variant{}, fmt.Errorf("walk: %w", err)
	}
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, body, doc); err != nil {
		return variant{}, fmt.Errorf("render: %w", err)
	}
	return variant{html: buf.String(), toc: toc}, nil
}

func plainText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := c.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))
		case *ast.String:
			b.Write(t.Value)
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

type frontmatter struct {
	Title   string
	Updated time.Time
	Summary []string
}

func splitFrontmatter(raw []byte) (frontmatter, []byte, error) {
	const delim = "---"
	trimmed := bytes.TrimLeft(raw, "\ufeff\r\n\t ")
	if !bytes.HasPrefix(trimmed, []byte(delim)) {
		return frontmatter{}, raw, nil
	}
	head, body, ok := bytes.Cut(trimmed[len(delim):], []byte("\n"+delim))
	if !ok {
		return frontmatter{}, nil, errors.New("frontmatter opening --- has no closing ---")
	}
	body = bytes.TrimLeft(body, "\r\n")

	rest, summary := cutSummary(head)
	var y struct {
		Title   string `yaml:"title"`
		Updated string `yaml:"updated"`
	}
	if err := yaml.Unmarshal(rest, &y); err != nil {
		return frontmatter{}, nil, fmt.Errorf("yaml: %w", err)
	}
	fm := frontmatter{Title: y.Title, Summary: summary}
	if t, err := time.Parse("2006-01-02", y.Updated); err == nil {
		fm.Updated = t
	}
	return fm, body, nil
}

// NOTE: summary bullets are read verbatim after "- ", so a bullet may hold a colon that YAML would read as a map.
func cutSummary(head []byte) (rest []byte, summary []string) { //nolint:nonamedreturns // the two parts differ only by role
	var kept [][]byte
	in := false
	for _, l := range bytes.Split(head, []byte("\n")) {
		t := bytes.TrimSpace(l)
		if string(t) == "summary:" {
			in = true
			continue
		}
		if in && len(l) > 0 && (l[0] == ' ' || l[0] == '\t') {
			if item, ok := bytes.CutPrefix(t, []byte("- ")); ok {
				summary = append(summary, string(bytes.TrimSpace(item)))
			}
			continue
		}
		in = false
		kept = append(kept, l)
	}
	return bytes.Join(kept, []byte("\n")), summary
}

func withoutContact(body []byte) []byte {
	var kept [][]byte
	for _, l := range bytes.Split(body, []byte("\n")) {
		if !bytes.Contains(l, []byte(contactToken)) {
			kept = append(kept, l)
		}
	}
	out := kept[:0]
	for i, l := range kept {
		if bytes.HasPrefix(l, []byte("#")) && emptySection(kept[i+1:]) {
			continue
		}
		out = append(out, l)
	}
	return bytes.Join(out, []byte("\n"))
}

func emptySection(rest [][]byte) bool {
	for _, l := range rest {
		if bytes.HasPrefix(l, []byte("#")) {
			return true
		}
		if len(bytes.TrimSpace(l)) > 0 {
			return false
		}
	}
	return true
}
