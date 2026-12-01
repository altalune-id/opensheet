-- +goose Up
-- +goose StatementBegin

-- NOTE: keeps the newest pending invite per org and address, so the unique index below can be built on existing data.
DELETE FROM {{.Schema}}.{{.TablePrefix}}invites i
USING {{.Schema}}.{{.TablePrefix}}invites newer
WHERE i.accepted_at IS NULL
  AND newer.accepted_at IS NULL
  AND newer.org_id = i.org_id
  AND lower(newer.email) = lower(i.email)
  AND (newer.created_at, newer.id) > (i.created_at, i.id);

-- SECURITY: one pending invite per org and address, so send and revoke loops cannot mail-bomb one person.
CREATE UNIQUE INDEX {{.TablePrefix}}invites_pending_org_email_key
  ON {{.Schema}}.{{.TablePrefix}}invites (org_id, lower(email))
  WHERE accepted_at IS NULL;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS {{.Schema}}.{{.TablePrefix}}invites_pending_org_email_key;
-- +goose StatementEnd
