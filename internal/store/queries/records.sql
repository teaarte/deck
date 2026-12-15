-- name: UpsertRecord :one
INSERT INTO record (project_id, collection, key, data, created_at, updated_at, process_id)
VALUES (sqlc.arg(project_id), sqlc.arg(collection), sqlc.arg(key), sqlc.arg(data), sqlc.arg(now), sqlc.arg(now), sqlc.narg(process_id))
ON CONFLICT (project_id, collection, key)
DO UPDATE SET data = excluded.data, updated_at = excluded.updated_at
RETURNING *;


-- name: ListRecords :many
SELECT * FROM record WHERE project_id = ? AND collection = ? ORDER BY id;


-- name: NewestRecord :one
SELECT * FROM record WHERE project_id = ? AND collection = ? ORDER BY id DESC LIMIT 1;


-- name: GetRecordByKey :one
SELECT * FROM record WHERE project_id = ? AND collection = ? AND key = ?;


-- name: CountRecords :many
SELECT collection, COUNT(*) AS n FROM record WHERE project_id = ? GROUP BY collection;


-- name: DeleteOneRecordDocuments :exec
DELETE FROM document WHERE record_id = ?;


-- name: GetRecord :one
SELECT * FROM record WHERE id = ?;


-- name: UpdateRecordData :execrows
UPDATE record SET data = sqlc.arg(data), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id) AND collection = sqlc.arg(collection) AND key = sqlc.arg(key);


-- name: CreateRecordSnapshot :exec
INSERT INTO record_snapshot (project_id, collection, from_revision, revision, records) VALUES (?, ?, ?, ?, ?);


-- name: FindRecordSnapshot :one
SELECT * FROM record_snapshot
WHERE project_id = sqlc.arg(project_id) AND collection = sqlc.arg(collection)
  AND from_revision <= sqlc.arg(revision) AND revision > sqlc.arg(revision)
ORDER BY id DESC LIMIT 1;


-- name: ParkRecordKey :exec
UPDATE record SET key = CAST(char(0) || 'migrating:' || id AS TEXT) WHERE id = ?;


-- name: DeleteRecord :exec
DELETE FROM record WHERE id = ?;


-- name: PutRecord :exec
UPDATE record SET key = sqlc.arg(key), data = sqlc.arg(data), updated_at = sqlc.arg(now) WHERE id = sqlc.arg(id);


-- name: InsertRecord :one
INSERT INTO record (id, project_id, collection, key, data, created_at, updated_at)
VALUES (sqlc.narg(id), sqlc.arg(project_id), sqlc.arg(collection), sqlc.arg(key), sqlc.arg(data), sqlc.arg(now), sqlc.arg(now)) RETURNING id;


-- name: RecordsMark :one
SELECT CAST(coalesce((SELECT n FROM record_mark WHERE project_id = ?), 0) AS INTEGER);


-- name: ListExpiredRecords :many
SELECT * FROM record WHERE project_id = sqlc.arg(project_id) AND collection = sqlc.arg(collection)
AND created_at < CAST(sqlc.arg(before) AS TEXT) ORDER BY id;


-- name: FieldValues :many
-- The texts a field of the records of a collection holds, a value or the items of a list, at most lim of them.
SELECT DISTINCT CAST(coalesce(j.value, '') AS TEXT) AS value
FROM record r, json_each(CASE json_type(r.data, CAST(sqlc.arg(path) AS TEXT)) WHEN 'array' THEN json_extract(r.data, CAST(sqlc.arg(path) AS TEXT)) ELSE json_array(json_extract(r.data, CAST(sqlc.arg(path) AS TEXT))) END) j
WHERE r.project_id = sqlc.arg(project_id) AND r.collection = sqlc.arg(collection) AND j.type = 'text'
LIMIT sqlc.arg(lim);


-- name: DeleteProjectRecordDocuments :exec
DELETE FROM document WHERE project_id = ? AND record_id IS NOT NULL;


-- name: DeleteProjectRecords :execrows
DELETE FROM record WHERE project_id = ?;


-- name: DropProjectMemory :exec
UPDATE document SET deleted_at = ? WHERE project_id = ? AND kind = 'memory' AND deleted_at IS NULL;


-- name: DeleteProjectRecordSnapshots :exec
DELETE FROM record_snapshot WHERE project_id = ?;


-- name: SizeWorkspaceRecords :many
-- The bytes the records of each module of a workspace hold, with the copies kept to undo their changes.
SELECT p.id AS project_id, CAST(
  coalesce((SELECT sum(length(CAST(r.collection AS BLOB)) + length(CAST(r.key AS BLOB)) + length(CAST(r.data AS BLOB)))
    FROM record r WHERE r.project_id = p.id), 0) +
  coalesce((SELECT sum(length(CAST(s.records AS BLOB))) FROM record_snapshot s WHERE s.project_id = p.id), 0) AS INTEGER) AS size
FROM project p WHERE p.workspace_id = sqlc.arg(workspace_id);
