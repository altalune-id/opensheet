-- +goose Up
-- +goose StatementBegin

-- SECURITY: row triggers never fire on TRUNCATE, so this statement trigger keeps audit_events append-only against it.
CREATE TRIGGER {{.TablePrefix}}audit_events_no_truncate
  BEFORE TRUNCATE ON {{.Schema}}.{{.TablePrefix}}audit_events
  FOR EACH STATEMENT EXECUTE FUNCTION {{.Schema}}.{{.TablePrefix}}audit_events_append_only();

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER IF EXISTS {{.TablePrefix}}audit_events_no_truncate ON {{.Schema}}.{{.TablePrefix}}audit_events;
-- +goose StatementEnd
