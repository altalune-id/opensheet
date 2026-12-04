package cli

import (
	"os"
	"strings"

	"github.com/spf13/cobra"

	"altalune.id/opensheet/internal/boot"
)

func newMCPCmd(bootServer ServerBootFn) *cobra.Command {
	return &cobra.Command{
		Use:     "mcp",
		Short:   "Serve the MCP tools over stdio as the system principal",
		Long:    "Serve the MCP tools over stdio for an AI agent, as the system principal of one org. Pass --org when several orgs exist, and --project to pin a project. Logs go to stderr; stdout carries only JSON-RPC.",
		GroupID: "runtime",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := withCfg(cmd)
			if err != nil {
				return err
			}
			srv, err := bootServer(cmd.Context(), cfg,
				boot.WithScheduler(false), boot.WithConsumer(false), boot.WithMailOutput(cmd.ErrOrStderr()))
			if err != nil {
				return err
			}
			defer func() { _ = srv.Close() }()
			return srv.RunMCP(cmd.Context(), rootSlug(cmd, "org", "OPENSHEET_ORG"), rootSlug(cmd, "project", "OPENSHEET_PROJECT"))
		},
	}
}

func rootSlug(cmd *cobra.Command, flag, env string) string {
	if f := cmd.Root().PersistentFlags().Lookup(flag); f != nil && f.Changed {
		return strings.TrimSpace(f.Value.String())
	}
	return strings.TrimSpace(os.Getenv(env))
}
