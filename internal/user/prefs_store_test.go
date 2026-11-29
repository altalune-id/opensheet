package user_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/user"
)

func assertLastProject(t *testing.T, store user.Store, seedProject func(owner uuid.UUID) uuid.UUID, deleteProject func(id uuid.UUID)) {
	t.Helper()
	ctx := t.Context()
	me, err := user.New("last-me@example.com", "Me", user.SourceLocal)
	require.NoError(t, err)
	other, err := user.New("last-other@example.com", "Other", user.SourceLocal)
	require.NoError(t, err)
	require.NoError(t, store.Save(ctx, me))
	require.NoError(t, store.Save(ctx, other))
	project := seedProject(me.ID)

	fresh, err := store.ByID(ctx, me.ID)
	require.NoError(t, err)
	assert.Equal(t, uuid.Nil, fresh.LastProjectID)

	require.NoError(t, store.SetLastProject(ctx, me.ID, project))
	require.NoError(t, store.Save(ctx, me))
	got, err := store.ByID(ctx, me.ID)
	require.NoError(t, err)
	assert.Equal(t, project, got.LastProjectID, "Save leaves last_project_id alone")
	byEmail, err := store.ByEmail(ctx, me.Email)
	require.NoError(t, err)
	assert.Equal(t, project, byEmail.LastProjectID)
	untouched, err := store.ByID(ctx, other.ID)
	require.NoError(t, err)
	assert.Equal(t, uuid.Nil, untouched.LastProjectID)

	assert.True(t, user.IsNotFoundError(store.SetLastProject(ctx, uuid.New(), project)))
	require.Error(t, store.SetLastProject(ctx, me.ID, uuid.New()), "a project that does not exist is refused by the foreign key")

	deleteProject(project)
	gone, err := store.ByID(ctx, me.ID)
	require.NoError(t, err)
	assert.Equal(t, uuid.Nil, gone.LastProjectID, "deleting the project clears the pointer")
}

func assertThemePrefs(t *testing.T, store user.Store) {
	t.Helper()
	ctx := t.Context()
	me, err := user.New("theme-me@example.com", "Me", user.SourceLocal)
	require.NoError(t, err)
	other, err := user.New("theme-other@example.com", "Other", user.SourceLocal)
	require.NoError(t, err)
	require.NoError(t, store.Save(ctx, me))
	require.NoError(t, store.Save(ctx, other))

	fresh, err := store.ByID(ctx, me.ID)
	require.NoError(t, err)
	assert.Empty(t, fresh.Theme)
	assert.Empty(t, fresh.ColorMode)

	require.NoError(t, store.UpdateThemePrefs(ctx, me.ID, "fam", "dark"))
	require.NoError(t, store.Save(ctx, me))

	got, err := store.ByID(ctx, me.ID)
	require.NoError(t, err)
	assert.Equal(t, "fam", got.Theme, "Save leaves theme alone")
	assert.Equal(t, "dark", got.ColorMode)

	byEmail, err := store.ByEmail(ctx, me.Email)
	require.NoError(t, err)
	assert.Equal(t, "dark", byEmail.ColorMode)

	untouched, err := store.ByID(ctx, other.ID)
	require.NoError(t, err)
	assert.Empty(t, untouched.ColorMode)

	assert.True(t, user.IsNotFoundError(store.UpdateThemePrefs(ctx, uuid.New(), "fam", "light")))
}

func assertTipsSeen(t *testing.T, store user.Store) {
	t.Helper()
	ctx := t.Context()
	me, err := user.New("tips-me@example.com", "Me", user.SourceLocal)
	require.NoError(t, err)
	other, err := user.New("tips-other@example.com", "Other", user.SourceLocal)
	require.NoError(t, err)
	require.NoError(t, store.Save(ctx, me))
	require.NoError(t, store.Save(ctx, other))

	fresh, err := store.ByID(ctx, me.ID)
	require.NoError(t, err)
	assert.Empty(t, fresh.TipsSeen)

	got, err := store.MarkTipsSeen(ctx, me.ID, []string{"a"})
	require.NoError(t, err)
	assert.Equal(t, []string{"a"}, got)

	got, err = store.MarkTipsSeen(ctx, me.ID, []string{"a", "b", "b"})
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, got, "appending is idempotent")

	require.NoError(t, store.Save(ctx, me))
	byID, err := store.ByID(ctx, me.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, byID.TipsSeen, "Save leaves tips_seen alone")

	byEmail, err := store.ByEmail(ctx, me.Email)
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, byEmail.TipsSeen)

	untouched, err := store.ByID(ctx, other.ID)
	require.NoError(t, err)
	assert.Empty(t, untouched.TipsSeen)

	_, err = store.MarkTipsSeen(ctx, uuid.New(), []string{"a"})
	assert.True(t, user.IsNotFoundError(err), "%v", err)
}

func assertTipsSeenConcurrent(t *testing.T, store user.Store) {
	t.Helper()
	ctx := t.Context()
	u, err := user.New("tips-race-"+uuid.NewString()+"@example.com", "Race", user.SourceLocal)
	require.NoError(t, err)
	require.NoError(t, store.Save(ctx, u))

	const rounds, writers = 20, 3
	for round := range rounds {
		ids := make([]string, writers)
		var wg sync.WaitGroup
		errs := make(chan error, writers)
		for i := range writers {
			ids[i] = fmt.Sprintf("r%d-w%d", round, i)
			wg.Go(func() {
				_, err := store.MarkTipsSeen(ctx, u.ID, []string{ids[i]})
				errs <- err
			})
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			require.NoError(t, err)
		}
		got, err := store.ByID(ctx, u.ID)
		require.NoError(t, err)
		for _, id := range ids {
			require.Contains(t, got.TipsSeen, id, "round %d lost a concurrent dismissal", round)
		}
	}
}
