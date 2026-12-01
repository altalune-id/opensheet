package boot

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/limits"
)

func TestMCPErrorPayload_LimitReached(t *testing.T) {
	re := &limits.ReachedError{Key: limits.OrgProjects, Max: 3, Name: "Acme", Reason: limits.ReasonLimit}
	p := mcpErrorPayload(context.Background(), re)
	require.Equal(t, "LIM001", p.Code)
	require.Equal(t, re.ToAppError().Message(), p.Message)
}
