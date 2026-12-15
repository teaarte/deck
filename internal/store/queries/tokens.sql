-- name: CreateToken :one
INSERT INTO automation_token (workspace_id, name, hash, commands, rights) VALUES (?, ?, ?, ?, ?) RETURNING *;


-- name: FindTokenByHash :one
SELECT * FROM automation_token WHERE hash = ? AND revoked_at IS NULL;


-- name: ListTokens :many
SELECT * FROM automation_token WHERE workspace_id = ? ORDER BY id;


-- name: RevokeToken :execrows
UPDATE automation_token SET revoked_at = CAST(sqlc.arg(now) AS TEXT)
WHERE id = sqlc.arg(id) AND workspace_id = sqlc.arg(workspace_id) AND revoked_at IS NULL;


-- name: GetToken :one
SELECT * FROM automation_token WHERE id = ?;


-- name: SetTokenTrusted :execrows
-- The owner vouches for what an automation token writes, or takes it back.
UPDATE automation_token SET trusted = sqlc.arg(trusted)
WHERE id = sqlc.arg(id) AND workspace_id = sqlc.arg(workspace_id) AND revoked_at IS NULL;


-- name: DeleteToken :execrows
-- Only a revoked token goes; the journal lines of its calls name it by id and stay.
DELETE FROM automation_token WHERE id = ? AND workspace_id = ? AND revoked_at IS NOT NULL;


-- name: RenameToken :execrows
-- The name the owner sees; nothing refers to a token by it.
UPDATE automation_token SET name = sqlc.arg(name)
WHERE id = sqlc.arg(id) AND workspace_id = sqlc.arg(workspace_id) AND revoked_at IS NULL;


-- name: SetTokenOff :execrows
-- The owner turns a token off, its calls refused until it is turned on, or on again.
UPDATE automation_token SET off = sqlc.arg(off)
WHERE id = sqlc.arg(id) AND workspace_id = sqlc.arg(workspace_id) AND revoked_at IS NULL;
