package handlers

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/apikey"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/web"
)

func hasUsableKey(ctx context.Context, keys *apikey.Service, projectID uuid.UUID) (bool, error) {
	ks, err := keys.List(ctx, projectID)
	if authz.IsDeniedError(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	now := time.Now()
	return slices.ContainsFunc(ks, func(k *apikey.APIKey) bool { return k.Usable(now) }), nil
}

func sheetName(sh *sheet.Sheet) string { return cmp.Or(sh.Tab, sh.Slug, sh.ID.String()) }

func firstPublic(sheets []*sheet.Sheet) *sheet.Sheet {
	if i := slices.IndexFunc(sheets, func(s *sheet.Sheet) bool { return s.Visibility == sheet.VisibilityPublic }); i >= 0 {
		return sheets[i]
	}
	return nil
}

func (d Deps) sheetURL(orgSlug, projectSlug, sheetSlug string) string {
	return strings.TrimRight(d.Cfg.HTTP.BaseURL, "/") + web.DataPath(d.Cfg.HTTP.BasePath, orgSlug, projectSlug, sheetSlug)
}
