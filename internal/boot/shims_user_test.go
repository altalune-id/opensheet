package boot

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/testutil/fakes"
	"altalune.id/opensheet/internal/user"
)

func TestUserStoreForAuth_CarriesDisplayPrefs(t *testing.T) {
	store := fakes.NewUser()
	u, err := user.New("prefs@example.com", "Prefs", user.SourceLocal)
	require.NoError(t, err)
	u.Theme, u.ColorMode, u.TipsSeen = "opensheet", "dark", []string{"t1"}
	u.LastProjectID = uuid.MustParse("6f1c2c1e-0000-4000-8000-000000000002")
	require.NoError(t, store.Save(t.Context(), u))

	ref, err := userStoreForAuth{store: store}.ByEmail(t.Context(), u.Email)
	require.NoError(t, err)
	assert.Equal(t, "opensheet", ref.Theme)
	assert.Equal(t, "dark", ref.ColorMode)
	assert.Equal(t, []string{"t1"}, ref.TipsSeen)
	assert.Equal(t, u.LastProjectID, ref.LastProjectID)
}
