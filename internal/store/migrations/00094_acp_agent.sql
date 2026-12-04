-- +goose Up
-- The ACP agents the owner adds: the command that starts one and the template of its environment, JSON lists of
-- strings. The agents deck ships are not rows.
CREATE TABLE acp_agent (
    name    TEXT PRIMARY KEY,
    command TEXT NOT NULL,
    env     TEXT NOT NULL DEFAULT '[]',
    skills  TEXT NOT NULL DEFAULT ''
);

-- +goose Down
DROP TABLE acp_agent;
