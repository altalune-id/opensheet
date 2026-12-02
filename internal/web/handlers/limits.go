package handlers

import (
	"context"
	"errors"
	"net/http"

	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/limits"
)

func (d Deps) limitMessage(ctx context.Context, err error) (string, bool) {
	re, ok := errors.AsType[*limits.ReachedError](err)
	if !ok {
		return "", false
	}
	return limits.Message(i18n.From(ctx).String(), d.Cfg.Mode, re, d.Cfg.Compliance.ContactEmail), true
}

func (d Deps) limitOr(ctx context.Context, err error, fallback string) string {
	if msg, ok := d.limitMessage(ctx, err); ok {
		return msg
	}
	return fallback
}

func (d Deps) limitBlocked(r *http.Request, err error, logMsg string) (msg, code string) { //nolint:nonamedreturns // message and code differ in role
	if err == nil {
		return "", ""
	}
	m, ok := d.limitMessage(r.Context(), err)
	if !ok {
		d.LogErr(logMsg, err)
		return "", ""
	}
	return m, ErrorRef(err)
}

func orgCreateQuiet(err error) bool {
	re, ok := errors.AsType[*limits.ReachedError](err)
	return ok && re.Key == limits.UserOrgsCreated && re.Max == 1
}
