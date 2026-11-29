package handlers

import (
	"cmp"
	"net/http"
	"strings"

	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/legal"
	"altalune.id/opensheet/internal/web"
	"altalune.id/opensheet/internal/web/templates"
)

// LegalHandler serves the embedded Terms and Privacy documents at /terms and /privacy.
type LegalHandler struct{ Deps }

// NewLegalHandler wires the handler.
func NewLegalHandler(d Deps) *LegalHandler { return &LegalHandler{Deps: d} }

// Register mounts the /terms and /privacy routes on mux.
func (h *LegalHandler) Register(mux web.Mux) {
	mux.HandleFunc("GET /terms", h.get(legal.TermsSlug, "legal.terms_title"))
	mux.HandleFunc("GET /privacy", h.get(legal.PrivacySlug, "legal.privacy_title"))
}

//i18n:use legal.terms_title
//i18n:use legal.privacy_title

func (h *LegalHandler) get(slug, titleKey string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		doc, err := legal.BySlug(slug)
		if err != nil {
			h.LogErr("legal: load", err)
			h.ErrorPage(w, r, http.StatusInternalServerError, "Load failed", "Could not load the document.", err)
			return
		}
		doc = doc.WithContact(h.Cfg.Compliance.ContactEmail)
		if t := i18n.TranslatorFrom(r.Context()).T(titleKey); t != titleKey {
			doc.Title = t
		}
		Render(w, r, templates.LegalLayout(h.Base(r, doc.Title), templates.LegalView{Doc: doc}))
	}
}

func (d Deps) legalURLs() (terms, privacy string) { //nolint:nonamedreturns // two URLs differ only by role
	terms = cmp.Or(strings.TrimSpace(d.Cfg.Compliance.TermsURL), web.Path(d.Cfg.HTTP.BasePath, "/terms"))
	privacy = cmp.Or(strings.TrimSpace(d.Cfg.Compliance.PrivacyURL), web.Path(d.Cfg.HTTP.BasePath, "/privacy"))
	return terms, privacy
}
