package spreadsheet_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/spreadsheet"
	"altalune.id/opensheet/internal/testutil/fakes"
)

func limitOpts(lim *fakes.Limits) []spreadsheet.Option {
	return []spreadsheet.Option{
		spreadsheet.WithUnitOfWork(fakes.UnitOfWork),
		spreadsheet.WithLimits(limits.NewService(lim, config.ModeCloud)),
	}
}

func countingSheetsServer(t *testing.T, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(readableTabsBody))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestRegister_LimitRefusedBeforeGoogleCall(t *testing.T) {
	store := fakes.NewSpreadsheet()
	ctx, tc := tenantCtx(t)
	for i := range 10 {
		seed(t, store, tc, "file-"+string(rune('a'+i)))
	}
	var hits atomic.Int32
	lim := fakes.NewLimits()
	svc, _ := newFullSvc(t, store, &fakeTokenSources{}, factoryFor(t, countingSheetsServer(t, &hits).URL),
		&fakeTokenSources{}, writerFactoryFor(t, "http://127.0.0.1:1"), append(limitOpts(lim), spreadsheet.WithBindGuard(connectedByCaller{}))...)

	_, err := svc.Register(ctx, uuid.New(), "file-new", "New")
	re, ok := errors.AsType[*limits.ReachedError](err)
	require.True(t, ok, "want *ReachedError, got %T: %v", err, err)
	assert.Equal(t, limits.ProjectSpreadsheets, re.Key)
	assert.Equal(t, int64(10), re.Max)
	assert.True(t, re.Hidden)
	assert.Zero(t, hits.Load(), "a refused register calls Google zero times")
}

func TestRegister_LimitCheckedUnderProjectLock(t *testing.T) {
	store := fakes.NewSpreadsheet()
	ctx, tc := tenantCtx(t)
	for i := range 9 {
		seed(t, store, tc, "file-"+string(rune('a'+i)))
	}
	var hits atomic.Int32
	lim := fakes.NewLimits()
	svc, _ := newFullSvc(t, store, &fakeTokenSources{}, factoryFor(t, countingSheetsServer(t, &hits).URL),
		&fakeTokenSources{}, writerFactoryFor(t, "http://127.0.0.1:1"), append(limitOpts(lim), spreadsheet.WithBindGuard(connectedByCaller{}))...)

	_, err := svc.Register(ctx, uuid.New(), "file-tenth", "Tenth")
	require.NoError(t, err)
	require.NotEmpty(t, lim.Locked)
	assert.Equal(t, []limits.Subject{{Kind: limits.SubjectProject, ID: tc.ProjectID}}, lim.Locked[len(lim.Locked)-1])
}

func TestProvision_RefusedBeforeGoogleCreate(t *testing.T) {
	lim := fakes.NewLimits()
	g := newProvisionRig(t, limitOpts(lim)...)
	for i := range 10 {
		seed(t, g.store, g.tc, "file-"+string(rune('a'+i)))
	}
	_, _, err := g.flow.Run(g.ctx, validProvision(uuid.New()))
	re, ok := errors.AsType[*limits.ReachedError](err)
	require.True(t, ok, "want *ReachedError, got %T: %v", err, err)
	assert.Equal(t, limits.ProjectSpreadsheets, re.Key)
	assert.Zero(t, g.google.createCount(), "a refusal leaves no file in the user's Drive")
}

func TestProvision_CountsEveryTab(t *testing.T) {
	lim := fakes.NewLimits()
	g := newProvisionRig(t, limitOpts(lim)...)
	sheetLimits := limits.NewService(lim, config.ModeCloud)
	var asked int64
	g.pub.allowed = func(n int64) error {
		asked = n
		return sheetLimits.Check(context.Background(), limits.ProjectSheets, limits.Subject{Kind: limits.SubjectProject, ID: g.tc.ProjectID}, 24+n-1)
	}
	_, _, err := g.flow.Run(g.ctx, validProvision(uuid.New()))
	re, ok := errors.AsType[*limits.ReachedError](err)
	require.True(t, ok, "24 sheets plus 2 tabs pass 25, got %T: %v", err, err)
	assert.Equal(t, limits.ProjectSheets, re.Key)
	assert.Equal(t, int64(2), asked, "Provision asks for every tab at once")
	assert.Zero(t, g.google.createCount())
	assert.Empty(t, g.pub.calls)
}

func TestProvision_RefusedAfterGoogleCreateDeletesTheFile(t *testing.T) {
	for _, failDelete := range []bool{false, true} {
		lim := fakes.NewLimits()
		g := newProvisionRig(t, limitOpts(lim)...)
		for i := range 9 {
			seed(t, g.store, g.tc, "file-"+string(rune('a'+i)))
		}
		g.google.failDelete = failDelete
		g.google.onCreate = func() { seed(t, g.store, g.tc, "raced") }

		_, _, err := g.flow.Run(g.ctx, validProvision(uuid.New()))
		re, ok := errors.AsType[*limits.ReachedError](err)
		require.True(t, ok, "want *ReachedError, got %T: %v", err, err)
		assert.Equal(t, limits.ProjectSpreadsheets, re.Key)
		assert.Equal(t, []string{"/files/NEWFILE"}, g.google.deletes, "a refusal after Google created the file deletes it once")
	}
}
