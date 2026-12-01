package spreadsheet_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/spreadsheet"
	"altalune.id/opensheet/internal/testutil/fakes"
)

func actions(entries []audit.Entry) string {
	out := make([]string, 0, len(entries))
	for i := len(entries) - 1; i >= 0; i-- {
		out = append(out, entries[i].Action)
	}
	return strings.Join(out, ",")
}

// SECURITY: binding another person's credential is a privilege, so each bind records the credential id; the spreadsheet title never reaches the log.
func TestAudit_ForeignBindRecorded(t *testing.T) {
	log := fakes.NewAudit(t)
	r := newBindRig(t, spreadsheet.WithAudit(log.Recording))
	theirs := r.credential(t, credential.KindServiceAccount, r.other)
	mine := r.credential(t, credential.KindServiceAccount, r.tc.UserID)

	_, err := r.svc.Register(r.as("admin"), mine, goodFileID, "Prices")
	require.NoError(t, err)
	require.Empty(t, log.Entries(t, r.tc.OrgID), "binding one's own credential is not audited")

	sp, err := r.svc.Register(r.as("admin"), theirs, "other-file-id-000000000000000000000000000", "Prices")
	require.NoError(t, err)
	_, err = r.svc.Rebind(r.as("admin"), sp.ID, mine)
	require.NoError(t, err)
	_, err = r.svc.Rebind(r.as("admin"), sp.ID, theirs)
	require.NoError(t, err)
	_, _, err = r.flow.Run(r.as("admin"), validProvision(theirs))
	require.NoError(t, err)

	entries := log.Entries(t, r.tc.OrgID)
	require.Equal(t, "spreadsheet.credential_bound,spreadsheet.credential_bound,spreadsheet.credential_bound,spreadsheet.writes_changed", actions(entries))
	for _, e := range entries {
		require.Equal(t, r.tc.ProjectID, e.ProjectID)
		for _, v := range e.Detail {
			require.NotContains(t, v, "Prices", "%s carries the title", e.Action)
		}
		if e.Action == "spreadsheet.credential_bound" {
			require.Equal(t, theirs.String(), e.Detail["credential_id"])
		}
	}
}

func TestAudit_SpreadsheetWritesSwitchRecorded(t *testing.T) {
	log := fakes.NewAudit(t)
	r := newBindRig(t, spreadsheet.WithAudit(log.Recording))
	sp := r.seedSpreadsheet(t, r.credential(t, credential.KindServiceAccount, r.tc.UserID))
	for _, w := range []bool{true, true, false} {
		_, err := r.svc.SetWritable(r.as("owner"), sp.ID, w)
		require.NoError(t, err)
	}
	entries := log.Entries(t, r.tc.OrgID)
	require.Equal(t, "spreadsheet.writes_changed,spreadsheet.writes_changed", actions(entries), "only a change is recorded")
	require.Equal(t, "false", entries[0].Detail["writable"])
	require.Equal(t, "true", entries[1].Detail["writable"])
}
