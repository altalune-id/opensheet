package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoad_ComplianceContactEmailFromEnv(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("OPENSHEET_COMPLIANCE_CONTACT_EMAIL", "help@example.com")
	t.Chdir(t.TempDir())

	cfg, err := Load("")
	require.NoError(t, err)
	require.Equal(t, "help@example.com", cfg.Compliance.ContactEmail)
}

func TestLoad_ComplianceContactEmailRejectsNonEmail(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("OPENSHEET_COMPLIANCE_CONTACT_EMAIL", "not-an-email")
	t.Chdir(t.TempDir())

	_, err := Load("")
	require.ErrorContains(t, err, "ContactEmail")
}
