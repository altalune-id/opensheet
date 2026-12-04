# opensheet deployment

The template page is [`deployment`](README.md); workers and the `serve` flag matrix are in
[`workers`](workers.md). This page is what opensheet adds.

## Required secrets under Postgres

`security.encryptionKey` and `http.stateSecret` are both required under `db.driver=postgres`, in
every mode. See [`config/opensheet.md`](../config/opensheet.md#rules-opensheet-adds).

## Upgrading to per-purpose signing keys

Every signed cookie and state now uses its own key derived from `http.stateSecret`, so cookies
issued before the upgrade stop verifying: everyone signs in again once, and a Google connect needs
a session started after the upgrade.

## Project grants and rolling deploys

A member, an invite or a key can be limited to chosen projects (`memberships.all_projects`,
`membership_projects`, `invites.all_projects`, `invite_projects`). A binary older than these
columns ignores them, so it lets every restricted member, key and token reach every project.

1. Deploy the release to every instance before anyone restricts a member or an invite.
2. A binary rollback without the migration Down lifts every restriction until the newer binary runs
   again. The Down makes every restricted member and invite unrestricted.

## Sign-up and invitation policies

| Mode                | Sign-in path                                  | Behavior                                                                                     |
| ------------------- | --------------------------------------------- | -------------------------------------------------------------------------------------------- |
| Selfhosted, no OIDC | Local `/login` (genesis + password-set users) | Works. No invites, no T&C step.                                                              |
| Selfhosted, no OIDC | `POST /orgs/{slug}/invites`                   | Blocked with 409; invites banner shown, form hidden.                                         |
| Selfhosted + OIDC   | Uninvited OIDC sign-in                        | Rejected before persistence; renders a 403 "not invited" page.                               |
| Selfhosted + OIDC   | Invited OIDC sign-in                          | User created, membership from invite, `/welcome` (T&C), then dashboard.                      |
| Cloud (OIDC forced) | Invited OIDC sign-in                          | Same as selfhosted + OIDC invited.                                                           |
| Cloud (OIDC forced) | Uninvited OIDC sign-in                        | User created, no silent org, redirect to `/signup/complete` to name the org + first project. |

Invite issuance requires `mode=cloud` or `oidc.issuer` set. `/signup/complete` runs only in cloud
mode; the T&C checkbox appears when `compliance.requireAcceptance=true`.

## Session sweep without the scheduler

NOTE: a Postgres deployment running with `scheduler.enabled=false` never runs `session-sweep`, so
it needs its own periodic `DELETE FROM <prefix>sessions WHERE expires_at < now()`.

## Registering opensheet in Othra

The steps are in [`deployment`](README.md#oidc). opensheet's resource servers take these scopes
(the catalog is in [`scopes`](../scopes/README.md)):

| Resource server | Scopes                                                                                                                                                                           |
| --------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `<base>/mcp`    | `sheets:read`, `members:read`                                                                                                                                                    |
| `<base>/api`    | `sheets:read`, `sheets:write`, `sheets:admin`, `spreadsheets:read`, `spreadsheets:write`, `credentials:read`, `credentials:write`, `cache:purge`, `apikeys:read`, `members:read` |

Not part of the registration:

- **The data plane** (`/api/v1/`) has no resource server of its own. It takes opensheet API keys
  and Othra tokens issued for `<base>/api`, sent as `Authorization: Bearer`, and serves no RFC 9728
  document. A token's person must be a member of the org in the path.
- **Google Sheets and Drive OAuth** (`google.oauth.*`, `/credentials/google/callback`) is
  opensheet's own client of Google for reading spreadsheets. It is not sign-in and has nothing to
  register in Othra. Its connect state is signed with its own key derived from `http.stateSecret`,
  and the callback completes only for the signed-in user who started it, while still a member of
  the project's organization.
