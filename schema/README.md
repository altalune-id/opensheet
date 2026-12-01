# schema

Embedded goose migrations for Postgres and SQLite, the runtime migrator, the
RLS boot-time guard, and the tenant-table registry consumed by `tenant.PgConn`.

Migrations are `.sql` templates rendered with `{{.Schema}}`, `{{.TablePrefix}}`,
and `{{.Role}}` before goose applies them. Both dialects satisfy the same
domain interfaces — SQLite is dev/demo, Postgres is production.

## Layout

```
schema/
├── migrations/postgres/    # 001_init … 028_invite_unique, VERSION
├── migrations/sqlite/      # 001_init … 024_invite_unique, VERSION
├── migrator.go             # goose runner, template rendering, embed FS
├── migrator_templatefs.go  # per-boot template-rendered file system
├── rls_guard.go            # boot-time BYPASSRLS assertion
├── table_guard.go          # boot-time check for tables with no org_id
└── tenant_tables_gen.go    # generated from RLS migrations (make tenant-tables)
```

The two dialects number independently — SQLite has no RLS or definer
migrations — so each `VERSION` pins its own highest `NNN`.

`TenantTableSuffixes` (in `tenant_tables_gen.go`) drives RLS policy
enforcement — every table in this list carries `org_id` and gets
`FORCE ROW LEVEL SECURITY` on Postgres. Regenerate with
`make tenant-tables` after adding a tenant-scoped table.

## Tables

`users`, `sessions`, `plan_limits` and `limit_overrides` are global (no `org_id`); every other
table is tenant-scoped and appears in `TenantTableSuffixes`.

```mermaid
erDiagram
    users ||--o{ memberships : "belongs to"
    projects |o--o{ users : "last opened"
    orgs ||--o{ memberships : "has"
    orgs ||--o{ projects : "owns"
    orgs ||--o{ invites : "pending"
    orgs ||--o{ roles : "defines"
    roles |o--o{ memberships : "custom role"
    roles |o--o{ invites : "custom role"
    memberships ||--o{ membership_projects : "grants"
    invites ||--o{ invite_projects : "grants"
    projects ||--o{ membership_projects : "granted"
    projects ||--o{ invite_projects : "granted"
    projects ||--o{ todos : "contains"
    projects ||--o{ blog_posts : "contains"
    blog_posts ||--o{ blog_post_tags : "tagged"
    projects ||--o{ api_keys : "project key"
    orgs ||--o{ api_keys : "org key"
    api_keys ||--o{ api_key_projects : "grants"
    projects ||--o{ api_key_projects : "granted"
    projects ||--o{ webhook_endpoints : "sends to"
    webhook_endpoints ||--o{ webhook_deliveries : "attempts"
    plan_limits }o..o{ orgs : "plan"
    limit_overrides }o..o| users : "subject"
    limit_overrides }o..o| orgs : "subject"
    limit_overrides }o..o| projects : "subject"
    orgs ||..o{ audit_events : "history, no FK"

    users {
        uuid id PK
        timestamptz suspended_at "null unless suspended"
        timestamptz last_sign_in_at
        text theme "empty means default"
        text color_mode "empty means system"
        text tips_seen "JSON array of tip ids"
        uuid last_project_id FK "hint only, SET NULL"
    }
    memberships {
        uuid org_id FK
        uuid user_id FK
        text role "owner|admin|member|custom"
        uuid role_id FK "set exactly when role is custom"
        bool all_projects "always true for an owner"
    }
    invites {
        uuid org_id FK
        text email "one pending per org and lower(email)"
        text role "owner|admin|member|custom"
        uuid role_id FK "set exactly when role is custom"
        bool all_projects "always true for an owner"
    }
    membership_projects {
        uuid org_id FK
        uuid membership_id FK
        uuid project_id FK
    }
    invite_projects {
        uuid org_id FK
        uuid invite_id FK
        uuid project_id FK
    }
    roles {
        uuid id PK
        uuid org_id FK
        text name "unique per org, ignoring case"
        text_array permissions "catalogue permissions"
        bigint version
    }
    projects {
        uuid id PK
        uuid org_id FK
        text slug "unique per org"
    }
    api_keys {
        uuid id PK
        uuid org_id FK
        uuid project_id FK "null for org and personal keys"
        text kind "project|org|personal"
        bool all_projects
        bytea secret_hash UK
        text secret_hint "last 4 chars"
        uuid created_by FK
    }
    api_key_projects {
        uuid org_id FK
        uuid key_id FK
        uuid project_id FK
    }
    audit_events {
        uuid id PK
        uuid org_id "no FK, outlives the org"
        uuid project_id "null for org-level events"
        text actor_kind "user|staff|api_key|system"
        uuid actor_id
        text action
        text target_kind
        text target_id
        jsonb detail "allowlisted keys only"
        timestamptz occurred_at
    }
```

Also tenant-scoped: `blog_categories`, `blog_tags`, `outbox_entries`, `bootstrap`.

## API keys

- **Three kinds, one table.** A `project` key has a `project_id` for life. An
  `org` key and a `personal` token have none and reach either every project
  (`all_projects`) or the rows in `api_key_projects`; a personal token's
  `created_by` is its owner. `api_keys_kind_shape` refuses any other mix.
- **A grant row cannot cross orgs.** Both foreign keys on `api_key_projects`
  are composite, `(org_id, key_id)` and `(org_id, project_id)`. RLS only
  checks the row's own `org_id`, and SQLite has no RLS at all.
- **Grants only widen.** The domain has no verb that removes a project; moving to
  all projects deletes the named rows in the same write.
- **New keys expire within a year** (`apikey.MaxLifetime`). `expires_at` may be
  null on existing rows.

## SECURITY DEFINER functions (Postgres)

Each one lifts RLS for a lookup that runs before any tenant scope exists, or for a trigger that writes across tenants.
All are owned by the migration role, with `EXECUTE` revoked from `PUBLIC`,
pinned by `TestMigrateUp_DefinerFunctionsAreOwnedByTheMigrationRole`.

| Function                                | Resolves                                                         |
| --------------------------------------- | ---------------------------------------------------------------- |
| `resolve_api_key_by_secret_hash(bytea)` | a key and its project grant, by hash                             |
| `resolve_org_by_slug(text)`             | an org from a path slug                                          |
| `resolve_invite_by_token_hash(text)`    | an invite and its project grant, from its link                   |
| `list_pending_invites_for_email(text)`  | invites waiting for a signing-up user                            |
| `list_orgs_for_user(uuid)`              | a user's orgs, to resolve their tenant                           |
| `list_org_ids()`                        | every org id, for cross-tenant jobs                              |
| `resolve_system_org()`                  | the singleton org on a selfhosted login                          |
| `revoke_keys_of_deleted_user()`         | trigger: revokes a deleted user's org and project keys           |
| `count_orgs_created_by(uuid)`           | the non-system orgs a user created, for `user.orgs_created`      |
| `is_staff(uuid)`                        | whether a user is a built-in owner or admin of the system org    |
| `admin_list_orgs()`                     | every org with its counts, for staff; never a title, tab or cell |
| `admin_list_users()`                    | every user with sign-in and suspension state, for staff          |

## Adding a migration

1. Add `NNN_<name>.sql` under `migrations/postgres/` and
   `migrations/sqlite/`, each at its own next number. Use goose
   `-- +goose Up` / `-- +goose Down` markers and `{{.Schema}}` /
   `{{.TablePrefix}}` template variables.
2. Bump `VERSION` in each dialect to its highest `NNN`.
3. If the new table carries `org_id`, add its RLS policy in the Postgres
   migration and run `make tenant-tables` to regenerate the registry.
4. A join table between tenant rows takes composite `(org_id, …)` foreign
   keys, so a row cannot pair one org's parent with another org's child.
5. If the migration must run as owner (DDL), prefix the block with
   `{{if .Role}}SET ROLE {{.Role}};{{end}}`.
6. SQLite cannot alter a column, so a change there rebuilds the table
   (`<t>_new`, copy, drop, rename). **Dropping the old table fires every
   child's `ON DELETE` action**. Save and restore those links, as
   `017_org_api_keys.sql` does for `todos.created_by_key_id`, and cover it
   with a migration test that runs with `foreign_keys(1)`.

## opensheet

### Numbering

Postgres `001`–`005` and `012`–`018`, and SQLite `001`–`003` and `010`–`015`, are the template's,
content byte-identical to it. They are **never edited, renamed, renumbered or deleted**.
opensheet's own are Postgres `006`–`011` and `019`–`028`, and SQLite `004`–`009` and `016`–`024`. A new template migration lands
at opensheet's next free number; a new opensheet migration takes the next free number too.

The template's later edits to Postgres `001_init` and `005_definer_functions` and SQLite
`001_init` are left out of every sync: opensheet `006_opensheet` (SQLite `004_opensheet`)
already creates `sessions` and refines the definer functions the same way. A fix opensheet needs
to a template object goes in a migration opensheet owns, never an edit to the template file.

`011_drop_legacy_api_keys` (SQLite `009`) drops opensheet's first `api_keys`, `api_key_sheets`
and `apikey_by_prefix` so the template's `api_keys` can follow. Those keys hashed only their
secret half, so they cannot be converted and must be re-minted.

NOTE: step 5 of "Adding a migration" does not hold. `templateVars` has no `Role` and rendering
uses `missingkey=error`, so `{{.Role}}` fails the migration. Migrations never `SET ROLE`; the
migrator connection does, from `db.migrator.role`.

### Sheet tables

All are tenant-scoped and carry `org_id` and `project_id`.

```mermaid
erDiagram
    users ||--o{ credentials : "authorized"
    projects ||--o{ credentials : "holds"
    projects ||--o{ spreadsheets : "registers"
    projects ||--o{ sheets : "publishes"
    credentials ||--o{ spreadsheets : "grants access"
    spreadsheets ||--o{ sheets : "has tabs"
    sheets ||--o{ sheet_snapshots : "cached as"
    sheets ||--o{ sheet_rows : "projected as"
    sheets ||--o{ sheet_write_attempts : "idempotency"

    credentials {
        uuid id PK
        text name "unique per project"
        text kind "service_account|google_oauth"
        text status "active|reauth_needed"
        uuid authorized_by_user_id FK
        text google_account_email
        bytea sealed "AES-256-GCM, AAD-bound"
    }
    spreadsheets {
        uuid id PK
        uuid credential_id FK "RESTRICT"
        text google_file_id "unique per project"
        text title
        bool writable
        text provision_key "unique per project when set"
    }
    sheets {
        uuid id PK
        uuid spreadsheet_id FK "CASCADE"
        text tab "empty means first tab"
        text slug "unique per project"
        text visibility "key|public"
        int cache_ttl_secs "0 means default, max 86400"
        bool writable
        bigint generation "staleness guard and write lock"
        bool contract_ok
        text contract_reason
    }
    sheet_snapshots {
        uuid sheet_id PK
        text tab PK
        text etag
        bytea payload "exact bytes served"
        timestamptz expires_at
    }
    sheet_rows {
        uuid sheet_id PK
        text tab PK "resolved name, never empty"
        text row_id PK "the tab's id column"
        int row_index "position in the fetched tab"
        jsonb data "deleted_at stripped"
        timestamptz deleted_at "tombstone"
    }
    sheet_write_attempts {
        uuid sheet_id PK
        text tab PK
        text idem_key PK
        text body_hash
        bytea payload
        bool done
        timestamptz expires_at
    }
```

- `sheet_snapshots.payload` is `bytea`, not `jsonb`, because `etag` hashes those exact bytes and
  `jsonb` would reorder keys and normalise numbers.
- `sheet_rows` is the queryable projection of a published tab, keyed on the tab's `id` column.
  `row_index` counts an interior blank row, so the spreadsheet row is `row_index + 2`. Its `jsonb`
  keys come back in Postgres' order, so the served body is rebuilt with `encoding/json`.
- `spreadsheets.provision_key` (`019`, SQLite `016`) is the idempotency key of the `Provision`
  call that created the document, `NULL` for one registered by hand. A partial unique index on
  `(project_id, provision_key)` makes a retried call find its first file instead of creating another.
- `020_revoke_orphan_keys` (SQLite `017`) adds the `users_revoke_keys` trigger: deleting a user
  revokes the org and project keys they created, in every org, before `created_by` goes `NULL`.
  The rows stay, so rows a key authored keep their reference. A personal token is left alone: a
  `NULL` owner already refuses it.
- `021_roles` (SQLite `018`) adds `roles`, an org's custom roles, and lets a membership or invite
  hold `role = 'custom'` with a `role_id`; a CHECK sets `role_id` exactly when the role is custom,
  and a composite `(org_id, role_id)` key keeps it inside the org. A held role cannot be deleted.
  SQLite rebuilds `memberships` and `invites`, which also gain `UNIQUE (org_id, id)`. Postgres
  replaces `resolve_invite_by_token_hash` and `list_pending_invites_for_email` to return `role_id`.
  The down deletes custom-role members and invites, which the restored CHECK refuses.
- `022_membership_projects` (SQLite `019`) gives `memberships` and `invites` a project grant:
  `all_projects` (default true, so existing rows keep every project) or the rows in
  `membership_projects` and `invite_projects`. A CHECK keeps every owner at `all_projects`. Both
  grant tables use composite `(org_id, ...)` keys, so a row cannot cross orgs. Postgres replaces
  the two invite functions again to return `all_projects` and `project_ids`. The down drops the
  grant, so every restricted member and invite reaches every project again.
- `023_user_prefs` (SQLite `020`) gives `users` its console preferences: `theme`, `color_mode`,
  `tips_seen` and `last_project_id`. All are additive with defaults, so existing users keep
  today's look. `last_project_id` is a hint the shell checks for reach before use; deleting the
  project sets it `NULL`, found through a partial index. The down drops the four columns.
- `024_limits` (SQLite `021`) adds `orgs.plan` (default `first`) and the global `plan_limits`
  (per plan and key) and `limit_overrides` (per user, org or project subject and key) tables; a
  `NULL` value is unlimited and a missing row falls back to the catalogue default for the mode.
  Neither table has a foreign key: an override outlives nothing it names. Postgres adds the
  definer `count_orgs_created_by(uuid)`. No seed and no backfill: rows already above a limit stay.
- `025_audit` (SQLite `022`) adds `audit_events`, the append-only org log behind the Activity
  page. A trigger refuses every `UPDATE` and `DELETE` on both engines; on Postgres the table has
  only `SELECT` and `INSERT` policies, so those match no row even before the trigger. `org_id`
  has no foreign key, so the log outlives the org. Postgres adds the definer `is_staff(uuid)`:
  only the built-in `owner` or `admin` role in the system org counts, never a custom role.
- `026_support` (SQLite `023`) adds `users.suspended_at` and `users.last_sign_in_at`. Postgres adds
  the definers `admin_list_orgs()` and `admin_list_users()` for the staff console: identity and
  counts only. The down drops both columns and both functions.
- `027_audit_truncate` (Postgres only) adds a statement trigger that refuses `TRUNCATE` on
  `audit_events`; row triggers never fire on it. SQLite has no `TRUNCATE`.
- `028_invite_unique` (SQLite `024`) deletes every pending invite but the newest per `(org_id,
lower(email))`, then adds the unique partial index `invites_pending_org_email_key` on that pair
  where `accepted_at IS NULL`, so an address holds one pending invite per org. Accepted invites
  are untouched. The down drops the index; deleted duplicates are not restored.
- `sheets.generation` guards the projection: a refresh captures it before fetching and discards
  its write if it moved, and a `PATCH` holds it as a per-sheet write lock.

SECURITY: `current_org_id` (`002`) is not a definer function. Every RLS policy calls it in `USING`
as the querying role, so revoking `EXECUTE` on it breaks every tenant-scoped read, and only under
`db.allowBypassRLS=false`. Never redefine it.
