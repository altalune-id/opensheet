-- +goose Up
-- +goose StatementBegin

ALTER TABLE {{.TablePrefix}}users ADD COLUMN theme TEXT NOT NULL DEFAULT '';
ALTER TABLE {{.TablePrefix}}users ADD COLUMN color_mode TEXT NOT NULL DEFAULT '';
ALTER TABLE {{.TablePrefix}}users ADD COLUMN tips_seen TEXT NOT NULL DEFAULT '[]';
ALTER TABLE {{.TablePrefix}}users ADD COLUMN last_project_id TEXT DEFAULT NULL REFERENCES {{.TablePrefix}}projects(id) ON DELETE SET NULL;
CREATE INDEX {{.TablePrefix}}users_last_project_idx
  ON {{.TablePrefix}}users (last_project_id) WHERE last_project_id IS NOT NULL;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX IF EXISTS {{.TablePrefix}}users_last_project_idx;
ALTER TABLE {{.TablePrefix}}users DROP COLUMN last_project_id;
ALTER TABLE {{.TablePrefix}}users DROP COLUMN tips_seen;
ALTER TABLE {{.TablePrefix}}users DROP COLUMN color_mode;
ALTER TABLE {{.TablePrefix}}users DROP COLUMN theme;

-- +goose StatementEnd
