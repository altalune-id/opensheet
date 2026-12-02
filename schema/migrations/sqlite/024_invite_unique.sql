-- +goose Up
-- +goose StatementBegin

-- NOTE: keeps the newest pending invite per org and address, so the unique index below can be built on existing data.
DELETE FROM {{.TablePrefix}}invites
WHERE accepted_at IS NULL
  AND EXISTS (
    SELECT 1 FROM {{.TablePrefix}}invites newer
    WHERE newer.accepted_at IS NULL
      AND newer.org_id = {{.TablePrefix}}invites.org_id
      AND lower(newer.email) = lower({{.TablePrefix}}invites.email)
      AND (newer.created_at, newer.id) > ({{.TablePrefix}}invites.created_at, {{.TablePrefix}}invites.id)
  );

-- SECURITY: one pending invite per org and address, so send and revoke loops cannot mail-bomb one person.
CREATE UNIQUE INDEX {{.TablePrefix}}invites_pending_org_email_key
  ON {{.TablePrefix}}invites (org_id, lower(email))
  WHERE accepted_at IS NULL;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS {{.TablePrefix}}invites_pending_org_email_key;
-- +goose StatementEnd
