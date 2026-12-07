-- name: AddUse :exec
-- A count of a day adds to the one kept; a module removed meanwhile keeps none.
INSERT INTO module_use (project_id, kind, screen, name, day, count)
SELECT sqlc.arg(project_id), sqlc.arg(kind), sqlc.arg(screen), sqlc.arg(name), sqlc.arg(day), sqlc.arg(count)
WHERE EXISTS (SELECT 1 FROM project WHERE id = sqlc.arg(project_id))
ON CONFLICT (project_id, kind, screen, name, day) DO UPDATE SET count = module_use.count + excluded.count;


-- name: DropUseBefore :exec
DELETE FROM module_use WHERE day < sqlc.arg(day);


-- name: ListUse :many
SELECT kind, screen, name, day, count FROM module_use WHERE project_id = sqlc.arg(project_id) AND day >= sqlc.arg(since)
ORDER BY day;
