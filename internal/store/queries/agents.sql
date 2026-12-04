-- name: GetACPAgent :one
SELECT * FROM acp_agent WHERE name = ?;


-- name: ListACPAgents :many
SELECT * FROM acp_agent ORDER BY name;


-- name: SetACPAgent :one
INSERT INTO acp_agent (name, command, env, skills) VALUES (?, ?, ?, ?)
ON CONFLICT (name) DO UPDATE SET command = excluded.command, env = excluded.env, skills = excluded.skills RETURNING *;


-- name: DeleteACPAgent :execrows
DELETE FROM acp_agent WHERE name = ?;


-- name: ModelsOfAgent :many
SELECT w.name AS workspace, m.name FROM model m JOIN workspace w ON w.id = m.workspace_id WHERE m.agent = ? ORDER BY w.name, m.name;
