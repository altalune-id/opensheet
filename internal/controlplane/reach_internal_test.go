package controlplane

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/org"
)

func TestPickListOrg_UppercaseIDMatches(t *testing.T) {
	o := &org.Org{ID: uuid.New(), Slug: "acme"}
	got, err := pickListOrg([]*org.Org{o}, strings.ToUpper(o.ID.String()))
	require.NoError(t, err)
	require.Equal(t, o.ID, got.ID)
}

func TestPickListOrg_UnknownIDNotCalledSlug(t *testing.T) {
	id := uuid.New()
	_, err := pickListOrg([]*org.Org{{ID: uuid.New(), Slug: "acme"}}, id.String())
	nf, ok := errors.AsType[*org.NotFoundError](err)
	require.True(t, ok, "got %T: %v", err, err)
	require.Equal(t, id.String(), nf.ID)
	require.Empty(t, nf.Slug)
}
