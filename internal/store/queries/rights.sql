-- name: ListGrants :many
SELECT * FROM right_grant WHERE project_id = ? ORDER BY name, who, subject;


-- name: ListWorkspaceGrants :many
SELECT g.* FROM right_grant g JOIN project p ON p.id = g.project_id WHERE p.workspace_id = ? ORDER BY g.project_id, g.name, g.who, g.subject;


-- name: SetGrant :exec
INSERT INTO right_grant (project_id, name, who, subject, answer, print, device_id, created_at, local)
VALUES (sqlc.arg(project_id), sqlc.arg(name), sqlc.arg(who), sqlc.arg(subject), sqlc.arg(answer), sqlc.arg(print), sqlc.arg(device_id), sqlc.arg(created_at), sqlc.arg(local))
ON CONFLICT (project_id, name, who, subject) DO UPDATE SET answer = excluded.answer, print = excluded.print,
    device_id = excluded.device_id, created_at = excluded.created_at, local = excluded.local,
    marked = CASE WHEN excluded.answer = 'always' THEN marked ELSE 0 END;


-- name: SetGrantMarked :execrows
-- The owner's answer that a grant of always also holds on a turn that read text from outside; an always again keeps it.
UPDATE right_grant SET marked = sqlc.arg(marked)
WHERE project_id = sqlc.arg(project_id) AND name = sqlc.arg(name) AND who = sqlc.arg(who) AND subject = sqlc.arg(subject) AND answer = 'always';


-- name: DeleteGrant :execrows
DELETE FROM right_grant WHERE project_id = ? AND name = ? AND who = ? AND subject = ?;


-- name: DeleteLoginGrants :exec
-- The answers of the modules of a workspace to the right login on a login that is removed.
DELETE FROM right_grant WHERE name = 'login' AND subject = sqlc.arg(subject)
  AND project_id IN (SELECT id FROM project WHERE workspace_id = sqlc.arg(workspace_id));
