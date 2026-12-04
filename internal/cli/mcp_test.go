package cli

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"altalune.id/opensheet/internal/boot"
	"altalune.id/opensheet/internal/platform/config"
)

func TestMCPCmd(t *testing.T) {
	setSelfhostedEnv(t)
	bootErr := errors.New("boot failed")
	run := func(t *testing.T, bootServer ServerBootFn, args ...string) (string, error) {
		t.Helper()
		var out bytes.Buffer
		root := NewRootCmd(bootServer, stubClientBoot)
		root.SetOut(&out)
		root.SetErr(&bytes.Buffer{})
		root.SetArgs(args)
		err := root.ExecuteContext(context.Background())
		return out.String(), err
	}

	t.Run("extra args are refused", func(t *testing.T) {
		if _, err := run(t, stubServerBoot, "mcp", "extra"); err == nil {
			t.Fatal("mcp extra: want an error")
		}
	})
	t.Run("remote flags are refused", func(t *testing.T) {
		if _, err := run(t, stubServerBoot, "mcp", "--url", "x"); !IsRemoteFlagError(err) {
			t.Fatalf("err = %v, want a RemoteFlagError", err)
		}
	})
	t.Run("a boot error propagates with nothing on stdout", func(t *testing.T) {
		var opts []boot.Option
		failing := func(_ context.Context, _ *config.Config, o ...boot.Option) (*boot.Server, error) {
			opts = o
			return nil, bootErr
		}
		out, err := run(t, failing, "mcp")
		if !errors.Is(err, bootErr) {
			t.Fatalf("err = %v, want the boot error", err)
		}
		if out != "" {
			t.Fatalf("stdout = %q, want nothing", out)
		}
		if len(opts) != 3 {
			t.Fatalf("boot got %d options, want scheduler off, consumer off and mail to stderr", len(opts))
		}
	})
	t.Run("is a runtime command", func(t *testing.T) {
		cmd, _, err := NewRootCmd(stubServerBoot, stubClientBoot).Find([]string{"mcp"})
		if err != nil || cmd.Name() != "mcp" || cmd.GroupID != "runtime" {
			t.Fatalf("mcp: cmd=%v group=%q err=%v", cmd, cmd.GroupID, err)
		}
	})
}

func TestRootSlug_FlagThenEnv(t *testing.T) {
	t.Setenv("OPENSHEET_ORG", " env-org ")
	root := NewRootCmd(stubServerBoot, stubClientBoot)
	if got := rootSlug(root, "org", "OPENSHEET_ORG"); got != "env-org" {
		t.Fatalf("env fallback = %q, want env-org", got)
	}
	if err := root.PersistentFlags().Set("org", "flag-org"); err != nil {
		t.Fatal(err)
	}
	if got := rootSlug(root, "org", "OPENSHEET_ORG"); got != "flag-org" {
		t.Fatalf("flag = %q, want flag-org", got)
	}
}

func TestMCPCmd_StdioErrorsExitCodes(t *testing.T) {
	if got := ExitCodeFor(&boot.StdioNoOrgError{}); got != ExitOnboardingRequired {
		t.Fatalf("no org: exit %d, want %d", got, ExitOnboardingRequired)
	}
	if got := ExitCodeFor(&boot.StdioOrgChoiceError{Slugs: []string{"a", "b"}}); got != ExitInvalidArg {
		t.Fatalf("org choice: exit %d, want %d", got, ExitInvalidArg)
	}
}
