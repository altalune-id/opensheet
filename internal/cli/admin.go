package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/platform/tenant"
)

func newAdminCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "admin",
		Short:   "Operator tasks on this deployment's database",
		GroupID: "runtime",
	}
	cmd.AddCommand(newAdminLimitsCmd())
	return cmd
}

func newAdminLimitsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "limits",
		Short: "List and change plan limits and per-subject overrides",
	}
	cmd.AddCommand(newAdminLimitsListCmd(), newAdminLimitsSetCmd(), newAdminLimitsUnsetCmd())
	return cmd
}

type limitTarget struct {
	plan, org, user, project string
}

func (f *limitTarget) bind(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.plan, "plan", limits.DefaultPlan, "plan whose limit to change, when no subject is named")
	cmd.Flags().StringVar(&f.org, "org", "", "org slug to override")
	cmd.Flags().StringVar(&f.user, "user", "", "user email to override")
	cmd.Flags().StringVar(&f.project, "project", "", "project id to override")
	cmd.MarkFlagsMutuallyExclusive("org", "user", "project")
}

func (f limitTarget) kind() limits.SubjectKind {
	switch {
	case f.org != "":
		return limits.SubjectOrg
	case f.user != "":
		return limits.SubjectUser
	case f.project != "":
		return limits.SubjectProject
	default:
		return ""
	}
}

type adminDB struct {
	conn  *sql.DB
	cfg   db.DBConfig
	store limits.Store
	svc   *limits.Service
}

func openAdminDB(cmd *cobra.Command) (*adminDB, error) {
	cfg, err := withCfg(cmd)
	if err != nil {
		return nil, err
	}
	conn, migCfg, err := openMigratorDB(cmd.Context(), cfg)
	if err != nil {
		return nil, err
	}
	pool := db.Pool{W: conn, R: conn}
	pc := tenant.NewPgConn(conn)
	a := &adminDB{conn: conn, cfg: migCfg.DB, store: limits.NewStore(migCfg.DB, pool)}
	rec := audit.Recording{UoW: tenant.NewUnitOfWork(migCfg.DB, pool, pc), Rec: audit.NewRecorder(migCfg.DB, pool, pc)}
	a.svc = limits.NewService(a.store, cfg.Mode, limits.WithAudit(rec, a.systemOrg))
	return a, nil
}

func (a *adminDB) systemOrg(ctx context.Context) (uuid.UUID, error) {
	name := a.cfg.TablePrefix + "orgs"
	q := "SELECT id FROM " + name + " WHERE system = 1 ORDER BY created_at, id LIMIT 1"
	if a.cfg.Driver == db.DriverPostgres {
		q = "SELECT id FROM " + a.cfg.Schema + "." + name + " WHERE system ORDER BY created_at, id LIMIT 1"
	}
	var raw string
	err := a.conn.QueryRowContext(ctx, q).Scan(&raw) //nolint:gosec // G202: the table is a fixed name with the configured prefix, never input
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("admin limits: find system org: %w", err)
	}
	return uuid.Parse(raw)
}

func (a *adminDB) lookup(ctx context.Context, table, column, value string) (uuid.UUID, error) {
	name := a.cfg.TablePrefix + table
	q := "SELECT id FROM " + name + " WHERE " + column + " = ?"
	if a.cfg.Driver == db.DriverPostgres {
		q = "SELECT id FROM " + a.cfg.Schema + "." + name + " WHERE " + column + " = $1"
	}
	var raw string
	if err := a.conn.QueryRowContext(ctx, q, value).Scan(&raw); err != nil { //nolint:gosec // G202: table and column are fixed names with the configured prefix, never input
		return uuid.Nil, err
	}
	return uuid.Parse(raw)
}

func (a *adminDB) subject(ctx context.Context, t limitTarget) (*limits.Subject, error) {
	var (
		id  uuid.UUID
		err error
	)
	switch t.kind() {
	case limits.SubjectOrg:
		id, err = a.lookup(ctx, "orgs", "slug", t.org)
	case limits.SubjectUser:
		id, err = a.lookup(ctx, "users", "email", strings.ToLower(strings.TrimSpace(t.user)))
	case limits.SubjectProject:
		pid, pErr := uuid.Parse(t.project)
		if pErr != nil {
			return nil, &UnknownProjectError{ID: t.project}
		}
		id, err = a.lookup(ctx, "projects", "id", pid.String())
		if errors.Is(err, sql.ErrNoRows) {
			return nil, &UnknownProjectError{ID: t.project}
		}
	default:
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("admin limits: find %s: %w", t.kind(), err)
	}
	return &limits.Subject{Kind: t.kind(), ID: id}, nil
}

func newAdminLimitsSetCmd() *cobra.Command {
	var target limitTarget
	cmd := &cobra.Command{
		Use:   "set <key> <value|unlimited>",
		Short: "Set a plan limit, or override it for one org, user or project",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			key := limits.Key(args[0])
			value, err := parseLimitValue(args[1])
			if err != nil {
				return err
			}
			if err := limits.Validate(key, target.kind()); err != nil {
				return err
			}
			return withSubject(cmd, target, func(ctx context.Context, a *adminDB, sub *limits.Subject) error {
				if sub == nil {
					return a.svc.SetPlan(ctx, target.plan, key, value, uuid.Nil)
				}
				return a.svc.SetOverride(ctx, *sub, key, value, uuid.Nil)
			})
		},
	}
	target.bind(cmd)
	return cmd
}

func newAdminLimitsUnsetCmd() *cobra.Command {
	var target limitTarget
	cmd := &cobra.Command{
		Use:   "unset <key>",
		Short: "Unset a plan limit or delete an override, reverting to the default",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			key := limits.Key(args[0])
			if err := limits.Validate(key, target.kind()); err != nil {
				return err
			}
			return withSubject(cmd, target, func(ctx context.Context, a *adminDB, sub *limits.Subject) error {
				if sub == nil {
					return a.svc.ClearPlan(ctx, target.plan, key)
				}
				return a.svc.DeleteOverride(ctx, *sub, key)
			})
		},
	}
	target.bind(cmd)
	return cmd
}

func withSubject(cmd *cobra.Command, target limitTarget, write func(ctx context.Context, a *adminDB, sub *limits.Subject) error) error {
	a, err := openAdminDB(cmd)
	if err != nil {
		return err
	}
	defer func() { _ = a.conn.Close() }()
	sub, err := a.subject(cmd.Context(), target)
	if err != nil {
		return err
	}
	return write(cmd.Context(), a, sub)
}

func newAdminLimitsListCmd() *cobra.Command {
	var plan string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "Print the catalogue defaults, the plan's rows and every override",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := withCfg(cmd)
			if err != nil {
				return err
			}
			a, err := openAdminDB(cmd)
			if err != nil {
				return err
			}
			defer func() { _ = a.conn.Close() }()
			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintln(out, "# defaults ("+string(cfg.Mode)+")")
			for _, d := range limits.Catalogue() {
				_, _ = fmt.Fprintf(out, "%s\t%s\t%s\n", d.Key, d.Subject, formatLimit(modeDefault(d, cfg.Mode)))
			}
			rows, err := a.store.ListPlan(cmd.Context(), plan)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(out, "# plan "+plan)
			for _, r := range rows {
				_, _ = fmt.Fprintf(out, "%s\t%s\t%s\n", r.Plan, r.Key, formatLimit(r.Value))
			}
			overrides, err := a.store.ListOverrides(cmd.Context())
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(out, "# overrides")
			for _, o := range overrides {
				_, _ = fmt.Fprintf(out, "%s\t%s\t%s\t%s\n", o.Subject.Kind, o.Subject.ID, o.Key, formatLimit(o.Value))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&plan, "plan", limits.DefaultPlan, "plan whose rows to print")
	return cmd
}

func modeDefault(d limits.Def, mode config.Mode) int64 {
	if mode == config.ModeCloud {
		return d.Cloud
	}
	return d.SelfHosted
}

func parseLimitValue(raw string) (int64, error) {
	if raw == "unlimited" {
		return limits.Unlimited, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("admin limits: value %q must be a non-negative integer or \"unlimited\"", raw)
	}
	return v, nil
}

func formatLimit(v int64) string {
	if v == limits.Unlimited {
		return "unlimited"
	}
	return strconv.FormatInt(v, 10)
}
