-- name: CreateProcess :one
INSERT INTO process (project_id, command, kind, state, provider, input, session_id, parent_id, depth, trigger_id, retry_key, ceiling_ms,
    manifest_revision, trial, folder, start_note, alone, started_at, follows_id, allows, run_now)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;


-- name: SetProcessAllows :exec
UPDATE process SET allows = ? WHERE id = ?;


-- name: MarkProcessWrote :exec
UPDATE process SET wrote = 1 WHERE id = ? AND wrote = 0;


-- name: CountDoneSince :one
-- The runs of a workspace done since a time, but those of the schedule that only read.
SELECT count(*) FROM process
WHERE state = 'done' AND finished_at >= CAST(sqlc.arg(since) AS TEXT)
  AND project_id IN (SELECT id FROM project WHERE workspace_id = sqlc.arg(workspace_id))
  AND NOT (kind IN ('script', 'tool') AND wrote = 0 AND (trigger_id IS NOT NULL OR retry_key LIKE 'trigger:%'));


-- name: GetProcess :one
SELECT * FROM process WHERE id = ?;


-- name: ListProcessesFiltered :many
-- model is a model by name, or an account: a connection by name, or an ACP agent by the models it runs on; state failed
-- is every failed run: failed, cut by a restart or done off its schema.
SELECT * FROM process
WHERE project_id IN (SELECT j.id FROM project j WHERE j.workspace_id = sqlc.arg(workspace_id))
  AND (CAST(sqlc.arg(project_id) AS INTEGER) = 0 OR project_id = CAST(sqlc.arg(project_id) AS INTEGER))
  AND (CAST(sqlc.arg(state) AS TEXT) = '' OR state = CAST(sqlc.arg(state) AS TEXT)
    OR CAST(sqlc.arg(state) AS TEXT) = 'failed' AND (state IN ('error', 'interrupted') OR state = 'done' AND not_by_schema = 1))
  AND (CAST(sqlc.arg(command) AS TEXT) = '' OR command = CAST(sqlc.arg(command) AS TEXT))
  AND (CAST(sqlc.arg(record) AS INTEGER) = 0 OR json_extract(input, '$.record') = CAST(sqlc.arg(record) AS INTEGER))
  AND (CAST(sqlc.arg(topic) AS INTEGER) = 0 OR id IN (SELECT t.id FROM process t WHERE t.project_id = CAST(sqlc.arg(master_id) AS INTEGER)
    AND json_extract(t.input, '$.topic') = CAST(sqlc.arg(topic) AS INTEGER)) OR parent_id IN (SELECT t.id FROM process t
    WHERE t.project_id = CAST(sqlc.arg(master_id) AS INTEGER) AND json_extract(t.input, '$.topic') = CAST(sqlc.arg(topic) AS INTEGER)))
  AND (CAST(sqlc.arg(since) AS TEXT) = '' OR started_at >= CAST(sqlc.arg(since) AS TEXT))
  AND (CAST(sqlc.arg(until) AS TEXT) = '' OR started_at < CAST(sqlc.arg(until) AS TEXT))
  AND (CAST(sqlc.arg(model) AS TEXT) = '' OR id IN (SELECT c.process_id FROM llm_call c WHERE c.process_id IS NOT NULL AND c.refused = 0
    AND (c.gen_ai_provider_name = CAST(sqlc.arg(model) AS TEXT) OR c.gen_ai_request_model = CAST(sqlc.arg(model) AS TEXT)
      OR c.gen_ai_response_model = CAST(sqlc.arg(model) AS TEXT)
      OR c.connection_id IN (SELECT k.id FROM connection k WHERE k.workspace_id = sqlc.arg(workspace_id) AND k.name = CAST(sqlc.arg(model) AS TEXT))
      OR c.gen_ai_provider_name IN (SELECT m.name FROM model m JOIN connection k ON k.id = m.connection_id
        WHERE m.workspace_id = sqlc.arg(workspace_id) AND m.agent = CAST(sqlc.arg(model) AS TEXT) AND k.api != 'cli'))))
ORDER BY id DESC LIMIT sqlc.arg(lim);


-- name: ListRecordProcesses :many
-- The processes of a record: those whose input field record names it.
SELECT * FROM process WHERE project_id = ? AND json_extract(input, '$.record') = CAST(sqlc.arg(record) AS INTEGER) ORDER BY id;


-- name: ListProcessesByState :many
SELECT * FROM process WHERE state = ? ORDER BY id;


-- name: ListWaitingFor :many
SELECT * FROM process WHERE state = 'waiting' AND wait_reason = ? ORDER BY id;


-- name: FindActiveProcess :one
SELECT * FROM process
WHERE project_id = ? AND command = ? AND retry_key = ? AND retry_key != '' AND trial = ?
  AND finished_at IS NULL
ORDER BY id DESC LIMIT 1;


-- name: FindSameWork :one
-- The newest open process of a command without a result handed in, of the same topic when topic is not 0.
SELECT * FROM process
WHERE project_id = ? AND command = ? AND trial = ? AND finished_at IS NULL AND submitted_at IS NULL
  AND (CAST(sqlc.arg(topic) AS INTEGER) = 0 OR json_extract(input, '$.topic') = CAST(sqlc.arg(topic) AS INTEGER))
ORDER BY id DESC LIMIT 1;


-- name: FindRecordProcess :one
-- The newest process of a command for a record that is open without a result handed in, or closed with a run after
-- it still to start.
SELECT * FROM process p
WHERE p.project_id = ? AND p.command = ? AND p.trial = ?
  AND json_extract(p.input, '$.record') = CAST(sqlc.arg(record) AS INTEGER)
  AND (p.finished_at IS NULL AND p.submitted_at IS NULL OR p.again != '' AND p.state != 'stopped' AND NOT EXISTS (SELECT 1 FROM process f WHERE f.follows_id = p.id))
ORDER BY p.id DESC LIMIT 1;


-- name: SetAgain :exec
UPDATE process SET again = ? WHERE id = ?;


-- name: DropAgain :execrows
-- Lets a record go of a run after that did not start, unless a newer call came meanwhile.
UPDATE process SET again = '' WHERE id = ? AND again = ?;


-- name: CreatedRecords :many
SELECT id FROM record WHERE process_id = ? AND project_id = ? ORDER BY id LIMIT 2;


-- name: ListTopicProcesses :many
-- The processes the replies of a topic started, newest first.
SELECT sqlc.embed(p), j.name AS project FROM process p JOIN project j ON j.id = p.project_id
WHERE p.parent_id IN (SELECT t.id FROM process t WHERE t.project_id = sqlc.arg(master_id) AND json_extract(t.input, '$.topic') = CAST(sqlc.arg(topic) AS INTEGER))
ORDER BY p.id DESC LIMIT sqlc.arg(lim);


-- name: ListOpenTopicProcesses :many
-- The processes the replies of a topic started that have not ended, newest first, and whether one waits for the owner.
-- finals are the states that end a process, process.Final as JSON (a sqlc.slice misnumbers the arguments after it).
SELECT sqlc.embed(p), j.name AS project,
    CAST(EXISTS (SELECT 1 FROM ask a WHERE a.process_id = p.id AND a.state = 'open') AS INTEGER) AS waits
FROM process p JOIN project j ON j.id = p.project_id
WHERE p.parent_id IN (SELECT t.id FROM process t WHERE t.project_id = sqlc.arg(master_id) AND json_extract(t.input, '$.topic') = CAST(sqlc.arg(topic) AS INTEGER))
  AND p.state NOT IN (SELECT value FROM json_each(CAST(sqlc.arg(finals) AS TEXT)))
ORDER BY p.id DESC LIMIT sqlc.arg(lim);


-- name: ListRecentTopicProcesses :many
-- The processes the replies of a topic started that ended since a time, the last ended first.
SELECT sqlc.embed(p), j.name AS project FROM process p JOIN project j ON j.id = p.project_id
WHERE p.parent_id IN (SELECT t.id FROM process t WHERE t.project_id = sqlc.arg(master_id) AND json_extract(t.input, '$.topic') = CAST(sqlc.arg(topic) AS INTEGER))
  AND p.finished_at >= sqlc.arg(since)
ORDER BY p.finished_at DESC LIMIT sqlc.arg(lim);


-- name: ListBusyTopics :many
-- The topics of a master whose reply or a process a reply started has not ended (finals, the states that end one, are
-- process.Final): when the first of them began and whether one waits for the owner.
SELECT CAST(json_extract(t.input, '$.topic') AS INTEGER) AS topic,
    CAST(MIN(COALESCE(p.reopened_at, p.started_at)) AS TEXT) AS since,
    CAST(MAX(EXISTS (SELECT 1 FROM ask a WHERE a.process_id = p.id AND a.state = 'open')) AS INTEGER) AS waits,
    CAST(COALESCE(group_concat(NULLIF(p.opens, ''), char(10)), '') AS TEXT) AS opens
FROM process p JOIN process t ON t.id IN (p.id, p.parent_id)
WHERE p.finished_at IS NULL AND p.state NOT IN (SELECT value FROM json_each(CAST(sqlc.arg(finals) AS TEXT)))
  AND t.project_id = sqlc.arg(master_id) AND json_extract(t.input, '$.topic') IS NOT NULL
GROUP BY 1;


-- name: ClaimProcess :execrows
-- A waiting process goes on when it waits for the reason given; its wait stays in the row for the next one.
UPDATE process SET state = 'running' WHERE id = sqlc.arg(id) AND state = 'waiting' AND wait_reason = sqlc.arg(reason);


-- name: EndWait :exec
UPDATE process SET wait_reason = '', wait_on = '', wait_silence = '', wait_until_ms = NULL
WHERE id = ? AND state = 'running' AND wait_reason != '';


-- name: UnclaimProcess :execrows
-- A process claimed back to running that could not start waits again as it did.
UPDATE process SET state = 'waiting' WHERE id = ? AND state = 'running';


-- name: FinishProcess :execrows
UPDATE process
SET state = ?, result = ?, not_by_schema = ?, error = ?, error_type = ?, error_details = ?, finished_at = ?, deadline_ms = NULL,
    silent_since_ms = NULL
WHERE id = ? AND state = 'running';


-- name: SubmitResult :execrows
UPDATE process SET result = ?, submitted_at = ? WHERE id = ? AND finished_at IS NULL;


-- name: SetProcessResult :exec
UPDATE process SET result = ? WHERE id = ?;


-- name: StopSubmittedProcess :execrows
-- A process stopped after it handed in its result ends done with that result.
UPDATE process SET state = 'done', not_by_schema = 0, finished_at = ?, deadline_ms = NULL, silent_since_ms = NULL
WHERE id = ? AND finished_at IS NULL AND submitted_at IS NOT NULL;


-- name: ListSubmittedRunning :many
-- The open processes that handed in their result before a time and still run.
SELECT * FROM process WHERE finished_at IS NULL AND submitted_at IS NOT NULL AND submitted_at < ? ORDER BY id;


-- name: StopParkedProcess :execrows
UPDATE process SET state = ?, error = ?, error_type = ?, error_details = ?, finished_at = ?, deadline_ms = NULL, silent_since_ms = NULL
WHERE id = ? AND finished_at IS NULL;


-- name: ReopenProcess :execrows
UPDATE process
SET state = 'running', error = '', error_type = '', error_details = '', result = '', submitted_at = NULL, not_by_schema = 0, dismissed = 0, finished_at = NULL, ceiling_ms = ?,
    deadline_ms = NULL, silent_since_ms = NULL, start_note = ?, wait_until_ms = NULL, reopened_at = ?
WHERE id = ? AND finished_at IS NOT NULL AND session_id != '';


-- name: StartCeiling :exec
UPDATE process SET deadline_ms = sqlc.arg(now) + ceiling_ms, output_ms = sqlc.arg(now), silent_since_ms = NULL
WHERE id = sqlc.arg(id) AND state = 'running' AND deadline_ms IS NULL;


-- name: PauseCeiling :exec
UPDATE process SET ceiling_ms = MAX(0, deadline_ms - CAST(sqlc.arg(now) AS INTEGER)), deadline_ms = NULL, silent_since_ms = NULL
WHERE id = sqlc.arg(id) AND state = 'running' AND deadline_ms IS NOT NULL;


-- name: PauseCeilingAtLastOutput :exec
UPDATE process SET ceiling_ms = MAX(0, deadline_ms - output_ms), deadline_ms = NULL, silent_since_ms = NULL
WHERE id = ? AND deadline_ms IS NOT NULL;


-- name: SetProcessOutput :exec
UPDATE process SET output_ms = ?, silent_since_ms = NULL WHERE id = ?;


-- name: MarkSilentProcesses :many
UPDATE process SET silent_since_ms = output_ms
WHERE state = 'running' AND deadline_ms IS NOT NULL AND silent_since_ms IS NULL AND output_ms <= sqlc.arg(before)
RETURNING id;


-- name: ListCeilingReached :many
SELECT id FROM process WHERE state = 'running' AND deadline_ms IS NOT NULL AND deadline_ms <= CAST(sqlc.arg(now) AS INTEGER);


-- name: ListCeilingNear :many
SELECT id, CAST(deadline_ms AS INTEGER) AS deadline_ms FROM process
WHERE state = 'running' AND kind = 'agent' AND deadline_ms > CAST(sqlc.arg(now) AS INTEGER) AND deadline_ms <= CAST(sqlc.arg(soon) AS INTEGER);


-- name: ListRunningChildren :many
SELECT id, command, state, wait_reason FROM process WHERE parent_id = ? AND finished_at IS NULL ORDER BY id;


-- name: SetProcessGroup :exec
UPDATE process SET pgid = ? WHERE id = ?;


-- name: ListProcessGroups :many
SELECT id, project_id, pgid, session_id, kind, provider FROM process WHERE pgid != 0;


-- name: PurgeEmptyProcesses :many
DELETE FROM process WHERE state = 'done' AND result = 'null' AND not_by_schema = 0 AND finished_at < CAST(sqlc.arg(before) AS TEXT)
  AND NOT EXISTS (SELECT 1 FROM ask a WHERE a.process_id = process.id AND a.kind IN ('call', 'unknown')
    AND (a.state = 'open' OR EXISTS (SELECT 1 FROM tool_call t WHERE t.ask_id = a.id AND t.run = 'running')))
  AND NOT EXISTS (SELECT 1 FROM record r WHERE r.process_id = process.id)
  AND NOT EXISTS (SELECT 1 FROM process c WHERE c.parent_id = process.id)
  AND NOT EXISTS (SELECT 1 FROM feed f WHERE f.process_id = process.id AND (f.for_master = 1 OR f.actions != '[]'))
RETURNING id;


-- name: StartProcessSession :exec
UPDATE process SET session_id = ?, start_note = ? WHERE id = ?;


-- name: RecentOutcomes :many
SELECT state FROM process
WHERE project_id = ? AND command = ? AND finished_at IS NOT NULL
ORDER BY id DESC LIMIT 3;


-- name: CountActiveOnProvider :one
SELECT count(*) FROM process
WHERE provider = sqlc.arg(provider) AND project_id IN (SELECT id FROM project WHERE workspace_id = sqlc.arg(workspace_id))
  AND finished_at IS NULL;


-- name: ListOpenProcesses :many
SELECT * FROM process
WHERE project_id IN (SELECT id FROM project WHERE workspace_id = sqlc.arg(workspace_id))
  AND (CAST(sqlc.arg(project_id) AS INTEGER) = 0 OR project_id = CAST(sqlc.arg(project_id) AS INTEGER))
  AND finished_at IS NULL
  AND (CAST(sqlc.arg(record) AS INTEGER) = 0 OR json_extract(input, '$.record') = CAST(sqlc.arg(record) AS INTEGER))
ORDER BY id DESC;


-- name: ListProjectProcessIDs :many
SELECT id FROM process WHERE project_id = ?;


-- name: LeaveRunning :execrows
-- A wait that fails at its term keeps the term of the same wait before it, so trying again does not move it.
UPDATE process SET state = 'waiting', wait_message = sqlc.arg(message), wait_fresh = sqlc.arg(fresh),
    wait_until_ms = CASE WHEN wait_reason = sqlc.arg(reason) AND wait_on = sqlc.arg(on_what) AND wait_silence = sqlc.arg(silence)
      AND wait_silence LIKE 'fail:%' AND wait_until_ms > CAST(sqlc.arg(now) AS INTEGER) THEN wait_until_ms ELSE sqlc.narg(until) END,
    wait_reason = sqlc.arg(reason), wait_on = sqlc.arg(on_what), wait_silence = sqlc.arg(silence),
    ceiling_ms = CASE WHEN deadline_ms IS NULL THEN ceiling_ms ELSE MAX(0, deadline_ms - CAST(sqlc.arg(now) AS INTEGER)) END,
    deadline_ms = NULL, silent_since_ms = NULL
WHERE id = sqlc.arg(id) AND state = 'running';


-- name: ListHeld :many
SELECT sqlc.embed(p), j.workspace_id FROM process p JOIN project j ON j.id = p.project_id
WHERE p.state = 'waiting' AND p.wait_reason NOT IN ('answer', 'sign_in')
ORDER BY p.id;


-- name: ListWaitsPast :many
-- The waits whose term passed and whose silence ends the process; an ask's own term ends a wait on the owner.
SELECT * FROM process
WHERE state = 'waiting' AND wait_silence LIKE 'fail:%' AND wait_reason NOT IN ('answer', 'sign_in')
  AND wait_until_ms <= CAST(sqlc.arg(now) AS INTEGER)
ORDER BY id;


-- name: RunsSince :many
-- The runs of each minute: all, failed as the Failed tab of the Schedule lists them, and started by a schedule.
SELECT CAST(substr(p.started_at, 1, 16) AS TEXT) AS minute, p.provider,
    CAST(count(*) AS INTEGER) AS runs,
    CAST(sum(CASE WHEN p.trial = 0 AND (p.state IN ('error', 'interrupted') OR p.state = 'done' AND p.not_by_schema = 1)
      THEN 1 ELSE 0 END) AS INTEGER) AS failed,
    CAST(sum(CASE WHEN p.trigger_id IS NOT NULL THEN 1 ELSE 0 END) AS INTEGER) AS scheduled
FROM process p JOIN project j ON j.id = p.project_id
WHERE j.workspace_id = sqlc.arg(workspace_id) AND p.started_at >= sqlc.arg(since)
GROUP BY minute, p.provider;


-- name: SetStartNote :exec
UPDATE process SET start_note = ? WHERE id = ?;


-- name: FindTriggeredChild :one
-- The run a trigger started after a process handed in its result or finished, whichever came first.
SELECT c.* FROM process c JOIN process p ON p.id = c.parent_id
WHERE c.parent_id = ? AND c.trigger_id = ? AND c.started_at >= COALESCE(p.submitted_at, p.finished_at) ORDER BY c.id LIMIT 1;


-- name: CountSlotAhead :one
SELECT count(*) FROM process p JOIN project j ON j.id = p.project_id
WHERE p.state = 'waiting' AND p.wait_reason = 'slot' AND j.workspace_id = sqlc.arg(workspace_id) AND p.id < sqlc.arg(id);


-- name: RootProjectOf :one
WITH RECURSIVE up(id, parent_id, project_id) AS (
    SELECT p.id, p.parent_id, p.project_id FROM process p WHERE p.id = sqlc.arg(id)
    UNION ALL
    SELECT p.id, p.parent_id, p.project_id FROM process p JOIN up ON p.id = up.parent_id
)
SELECT project_id FROM up WHERE parent_id IS NULL LIMIT 1;


-- name: DescendsFrom :one
-- Whether the parent_id chain of a process reaches the ancestor.
WITH RECURSIVE up(id, parent_id) AS (
    SELECT p.id, p.parent_id FROM process p WHERE p.id = sqlc.arg(id)
    UNION
    SELECT p.id, p.parent_id FROM process p JOIN up ON p.id = up.parent_id
)
SELECT count(*) FROM process a WHERE a.id = sqlc.arg(ancestor) AND a.id IN (SELECT parent_id FROM up);


-- name: DescendsFromProject :one
-- Whether the parent_id chain of a process reaches a process of the project.
WITH RECURSIVE up(id, parent_id) AS (
    SELECT p.id, p.parent_id FROM process p WHERE p.id = sqlc.arg(id)
    UNION
    SELECT p.id, p.parent_id FROM process p JOIN up ON p.id = up.parent_id
)
SELECT count(*) FROM process a WHERE a.project_id = sqlc.arg(project_id) AND a.id IN (SELECT parent_id FROM up);


-- name: CreateProcessRemark :one
-- A message a process sent to a live one, delivered when the turn took it.
INSERT INTO process_remark (process_id, text, created_at, delivered_at, author)
SELECT p.id, CAST(sqlc.arg(text) AS TEXT), CAST(sqlc.arg(created_at) AS TEXT), sqlc.narg(delivered_at), 'process' FROM process p
WHERE p.id = sqlc.arg(process_id) AND p.finished_at IS NULL
RETURNING id;


-- name: ListTreeChanges :many
WITH RECURSIVE tree(id) AS (
    SELECT CAST(sqlc.arg(id) AS INTEGER)
    UNION ALL
    SELECT p.id FROM process p JOIN tree ON p.parent_id = tree.id
)
SELECT * FROM feed WHERE kind = 'change' AND undone_at IS NULL AND line_id IS NULL AND process_id IN (SELECT id FROM tree) ORDER BY id LIMIT 200;


-- name: ListTreeRecords :many
WITH RECURSIVE tree(id) AS (
    SELECT CAST(sqlc.arg(id) AS INTEGER)
    UNION ALL
    SELECT p.id FROM process p JOIN tree ON p.parent_id = tree.id
)
SELECT r.id, r.collection, r.key, j.name AS project FROM record r JOIN project j ON j.id = r.project_id
WHERE r.process_id IN (SELECT id FROM tree) ORDER BY r.id LIMIT 200;


-- name: ListTreeFiles :many
WITH RECURSIVE tree(id) AS (
    SELECT CAST(sqlc.arg(id) AS INTEGER)
    UNION ALL
    SELECT p.id FROM process p JOIN tree ON p.parent_id = tree.id
)
SELECT f.id, f.name, f.size, j.name AS project FROM file f JOIN project j ON j.id = f.project_id
WHERE f.process_id IN (SELECT id FROM tree) AND f.owner_kind NOT IN ('trash', 'keeping') ORDER BY f.id LIMIT 200;


-- name: ListChildProcesses :many
SELECT sqlc.embed(p), j.name AS project FROM process p JOIN project j ON j.id = p.project_id
WHERE p.parent_id = sqlc.arg(parent_id) ORDER BY p.id;


-- name: ListFailedProcesses :many
-- Failed processes of the week the owner has not closed and no later run made good (of its record or input, or one
-- that follows it), newest first; not trials nor failures for want of deck's tools, which a row of health shows.
SELECT p.* FROM process p
WHERE p.project_id IN (SELECT id FROM project WHERE workspace_id = sqlc.arg(workspace_id))
  AND (CAST(sqlc.arg(project_id) AS INTEGER) = 0 OR p.project_id = CAST(sqlc.arg(project_id) AS INTEGER))
  AND (CAST(sqlc.arg(id) AS INTEGER) = 0 OR p.id = CAST(sqlc.arg(id) AS INTEGER))
  AND (p.state IN ('error', 'interrupted') OR (p.state = 'done' AND p.not_by_schema = 1)) AND p.trial = 0 AND p.dismissed = 0
  AND p.error_type != 'deck.tools'
  AND coalesce(p.reopened_at, p.started_at) >= CAST(sqlc.arg(since) AS TEXT)
  AND NOT EXISTS (SELECT 1 FROM process q WHERE q.project_id = p.project_id AND q.command = p.command AND q.id > p.id
    AND q.state = 'done' AND q.not_by_schema = 0 AND q.trial = 0
    AND CASE WHEN json_extract(p.input, '$.record') IS NULL THEN q.input = p.input
      ELSE json_extract(q.input, '$.record') = json_extract(p.input, '$.record') END)
  AND NOT EXISTS (SELECT 1 FROM process f WHERE f.follows_id = p.id
    AND (f.finished_at IS NULL OR f.state = 'done' AND f.not_by_schema = 0))
ORDER BY p.id DESC LIMIT sqlc.arg(lim);


-- name: DismissFailures :exec
-- Closes the failures a process stands for in the cockpit: it and the earlier ones of its command.
UPDATE process SET dismissed = 1
WHERE project_id = sqlc.arg(project_id) AND command = sqlc.arg(command)
  AND id <= sqlc.arg(id) AND finished_at IS NOT NULL AND dismissed = 0 AND trial = 0;


-- name: RecentDurations :many
-- How long the last finished runs of a command took, in milliseconds.
SELECT CAST((julianday(finished_at) - julianday(coalesce(reopened_at, started_at))) * 86400000 AS INTEGER) AS ms FROM process
WHERE project_id = ? AND command = ? AND state = 'done' AND finished_at IS NOT NULL ORDER BY id DESC LIMIT 20;


-- name: ListFollowers :many
-- The processes that repeat, continue or fix a process, oldest first.
SELECT id, command, state, provider FROM process WHERE follows_id = ? ORDER BY id;


-- name: SetFollows :exec
UPDATE process SET follows_id = sqlc.arg(follows) WHERE id = sqlc.arg(id) AND follows_id IS NULL;


-- name: ProcessMadeGood :one
-- A later run made a failed process good, by the rule of ListFailedProcesses: of its record or input, or one that
-- follows it and works or still goes.
SELECT EXISTS (SELECT 1 FROM process q WHERE q.project_id = p.project_id AND q.command = p.command AND q.id > p.id
    AND q.state = 'done' AND q.not_by_schema = 0 AND q.trial = 0
    AND CASE WHEN json_extract(p.input, '$.record') IS NULL THEN q.input = p.input
      ELSE json_extract(q.input, '$.record') = json_extract(p.input, '$.record') END)
  OR EXISTS (SELECT 1 FROM process f WHERE f.follows_id = p.id
    AND (f.finished_at IS NULL OR f.state = 'done' AND f.not_by_schema = 0))
FROM process p WHERE p.id = ?;


-- name: EarlierRun :one
-- A run of the same command before this one that has not ended.
SELECT id FROM process
WHERE project_id = ? AND command = ? AND trial = ? AND id < ? AND finished_at IS NULL
ORDER BY id LIMIT 1;


-- name: OtherRun :one
-- Another run of the same command that has not ended.
SELECT id FROM process
WHERE project_id = ? AND command = ? AND trial = ? AND id != ? AND finished_at IS NULL
ORDER BY id LIMIT 1;


-- name: ListEpisodeProcesses :many
-- The processes of a workspace that finished in a period, not trials nor done with nothing, oldest first.
-- CROSS JOIN keeps process outer, so the period reads process_episode in order.
SELECT p.id, j.name AS project, p.command, p.state, p.error_type, p.error, p.provider, p.started_at,
    CAST(p.finished_at AS TEXT) AS finished_at,
    CAST(COALESCE((SELECT group_concat(DISTINCT c.gen_ai_provider_name) FROM llm_call c WHERE c.process_id = p.id AND c.refused = 0), '') AS TEXT) AS models,
    CAST(COALESCE(json_extract(p.input, '$.topic'), 0) AS INTEGER) AS topic
FROM process p CROSS JOIN project j ON j.id = p.project_id
WHERE j.workspace_id = sqlc.arg(workspace_id)
  AND (CAST(sqlc.arg(project_id) AS INTEGER) = 0 OR p.project_id = CAST(sqlc.arg(project_id) AS INTEGER))
  AND p.trial = 0 AND p.finished_at >= CAST(sqlc.arg(since) AS TEXT) AND p.finished_at < CAST(sqlc.arg(until) AS TEXT)
  AND NOT (p.state = 'done' AND p.result = 'null' AND p.not_by_schema = 0)
ORDER BY p.finished_at, p.id LIMIT sqlc.arg(lim);


-- name: ListEpisodeIncidents :many
-- The incidents of processes deck handed to the master in a period, oldest first; the newest of each key.
SELECT CAST(COALESCE(h.about, 0) AS INTEGER) AS process, h.type AS kind, j.name AS project, h.at
FROM master_handover h JOIN project j ON j.id = h.project_id
WHERE h.workspace_id = sqlc.arg(workspace_id) AND h.kind = 'incident'
  AND (CAST(sqlc.arg(project_id) AS INTEGER) = 0 OR h.project_id = CAST(sqlc.arg(project_id) AS INTEGER))
  AND h.at >= CAST(sqlc.arg(since) AS TEXT) AND h.at < CAST(sqlc.arg(until) AS TEXT)
ORDER BY h.at, h.key LIMIT sqlc.arg(lim);


-- name: GetMasterHandover :one
SELECT * FROM master_handover WHERE workspace_id = ? AND key = ?;


-- name: SetMasterHandover :exec
INSERT INTO master_handover (workspace_id, key, project_id, command, kind, type, about, process_id, state, at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (workspace_id, key) DO UPDATE SET kind = excluded.kind, type = excluded.type, about = excluded.about,
    process_id = excluded.process_id, state = excluded.state, at = excluded.at;


-- name: ListMasterOnIt :many
-- The project and command of each failure a run of the master that has not ended took, with that run.
SELECT h.project_id, h.command, sqlc.embed(p) FROM master_handover h JOIN process p ON p.id = h.process_id
WHERE h.workspace_id = ? AND h.state = 'started' AND p.finished_at IS NULL;


-- name: FindKeyedProcess :one
-- A process of a command started under a key, open or finished.
SELECT * FROM process WHERE project_id = ? AND command = ? AND retry_key = ? AND retry_key != '' ORDER BY id LIMIT 1;

-- name: ListSessionProcesses :many
SELECT id FROM process WHERE project_id = ? AND session_id = ? AND id != ? ORDER BY id DESC LIMIT ?;


-- name: CutOldProcesses :execrows
UPDATE process SET
  input = CASE WHEN length(input) > 1000 AND input NOT LIKE '{"cut":%' THEN json_object('cut', substr(input, 1, 500)) ELSE input END,
  result = CASE WHEN length(result) > 1000 AND result NOT LIKE '{"cut":%' THEN json_object('cut', substr(result, 1, 500)) ELSE result END
WHERE project_id = sqlc.arg(project_id) AND finished_at IS NOT NULL AND finished_at < CAST(sqlc.arg(before) AS TEXT)
  AND (length(input) > 1000 AND input NOT LIKE '{"cut":%' OR length(result) > 1000 AND result NOT LIKE '{"cut":%');


-- name: MarkProcessRead :exec
-- A process read untrusted text: what and from where, the first that marked it.
UPDATE process SET read_untrusted = ?, read_from = ? WHERE id = ? AND read_untrusted = '';


-- name: SetProcessValued :exec
UPDATE process SET holds_valued = 1 WHERE id = ? AND holds_valued = 0;


-- name: SetProcessOpens :exec
UPDATE process SET opens = ? WHERE id = ?;


-- name: SessionRead :one
-- What untrusted text a process of the same session read, which the session keeps.
SELECT read_untrusted, read_from FROM process
WHERE session_id = sqlc.arg(session) AND session_id != '' AND read_untrusted != '' AND id != sqlc.arg(id)
ORDER BY read_untrusted DESC LIMIT 1;


-- name: TopicRead :one
-- A process with untrusted text whose words a topic holds, and what it read.
SELECT p.id, p.read_untrusted, p.read_from FROM chat_message m JOIN process p ON p.id = m.process_id
WHERE m.topic_id = ? AND m.process_id != 0 AND p.read_untrusted != '' ORDER BY m.id LIMIT 1;


-- name: SessionTopicRead :one
-- A process with untrusted text whose words a topic holds since a session of it took its first message.
SELECT p.id, p.read_untrusted, p.read_from FROM chat_message m JOIN process p ON p.id = m.process_id
WHERE m.topic_id = sqlc.arg(topic) AND m.process_id != 0 AND p.read_untrusted != ''
  AND m.id >= (SELECT MIN(s.id) FROM chat_message s JOIN process sp ON sp.id = s.process_id
    WHERE s.topic_id = sqlc.arg(topic) AND sp.session_id = sqlc.arg(session))
ORDER BY m.id LIMIT 1;


-- name: ListProjectOpensSince :many
SELECT id, opens, read_untrusted, started_at FROM process
WHERE project_id = sqlc.arg(project_id) AND started_at >= sqlc.arg(since) AND (opens != '' OR read_untrusted != '')
ORDER BY id;


-- name: CutOldAsks :execrows
-- A closed ask of a run past its term keeps no payload; an open one stays whole.
UPDATE ask SET payload = '{}'
WHERE state != 'open' AND payload != '{}' AND process_id IN (SELECT p.id FROM process p
  WHERE p.project_id = sqlc.arg(project_id) AND p.finished_at IS NOT NULL AND p.finished_at < CAST(sqlc.arg(before) AS TEXT));


-- name: PurgeTriggerRuns :many
-- The runs of a trigger past its last kept ones go, but a failed one, one that waits on an ask, made records or children.
DELETE FROM process
WHERE process.project_id = sqlc.arg(project_id) AND process.trigger_id IS NOT NULL AND process.finished_at IS NOT NULL
  AND process.state IN ('done', 'stopped')
  AND (SELECT COUNT(*) FROM process n WHERE n.trigger_id = process.trigger_id AND n.id > process.id) >= CAST(sqlc.arg(kept) AS INTEGER)
  AND NOT EXISTS (SELECT 1 FROM ask a WHERE a.process_id = process.id AND a.state = 'open')
  AND NOT EXISTS (SELECT 1 FROM record r WHERE r.process_id = process.id)
  AND NOT EXISTS (SELECT 1 FROM process c WHERE c.parent_id = process.id)
RETURNING id;


-- name: HeldSessions :many
-- The sessions the open processes of a project hold.
SELECT DISTINCT session_id FROM process WHERE project_id = ? AND finished_at IS NULL AND session_id != '';
