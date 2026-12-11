-- name: LogModelCall :exec
-- A call of a process takes the project and command of the process; one without a process, such as a self-check, its own.
INSERT INTO llm_call (workspace_id, project_id, process_id, command, connection_id, gen_ai_provider_name, gen_ai_request_model,
    gen_ai_response_model, gen_ai_usage_input_tokens, gen_ai_usage_output_tokens, gen_ai_usage_cache_read_input_tokens,
    gen_ai_usage_cache_creation_input_tokens, duration_ms, cost_usd, created_at, session_cost_usd, subscription, refused)
VALUES (sqlc.arg(workspace_id),
    COALESCE((SELECT p.project_id FROM process p WHERE p.id = sqlc.narg(process_id)), CAST(sqlc.narg(project_id) AS INTEGER)), sqlc.narg(process_id),
    COALESCE((SELECT p.command FROM process p WHERE p.id = sqlc.narg(process_id)), CAST(sqlc.arg(command) AS TEXT)),
    sqlc.narg(connection_id),
    sqlc.arg(provider), sqlc.arg(request_model), sqlc.arg(response_model), sqlc.arg(input_tokens), sqlc.arg(output_tokens),
    sqlc.arg(cache_read_tokens), sqlc.arg(cache_creation_tokens), sqlc.arg(duration_ms), sqlc.narg(cost_usd), sqlc.arg(created_at),
    sqlc.narg(session_cost_usd), sqlc.arg(subscription), sqlc.arg(refused));


-- name: LastSessionCost :one
SELECT CAST(l.session_cost_usd AS REAL) FROM llm_call l JOIN process p ON p.id = l.process_id
WHERE p.session_id = sqlc.arg(session_id) AND l.session_cost_usd IS NOT NULL ORDER BY l.id DESC LIMIT 1;


-- name: ListTurnCalls :many
SELECT gen_ai_provider_name, gen_ai_request_model, gen_ai_response_model, cost_usd, subscription FROM llm_call WHERE process_id = ? AND refused = 0 ORDER BY id;


-- name: SpendByCommand :many
-- by_model folds the projects and commands of a model into one row; since leaves out older calls.
SELECT CAST(CASE WHEN CAST(sqlc.arg(by_model) AS INTEGER) = 1 THEN 0 ELSE COALESCE(c.project_id, 0) END AS INTEGER) AS project_id,
    CAST(CASE WHEN CAST(sqlc.arg(by_model) AS INTEGER) = 1 THEN '' ELSE c.command END AS TEXT) AS command,
    c.gen_ai_provider_name AS provider, c.gen_ai_request_model AS model,
    CAST(count(*) AS INTEGER) AS calls,
    CAST(count(*) FILTER (WHERE c.cost_usd IS NULL AND c.subscription = 0) AS INTEGER) AS unpriced,
    CAST(sum(c.gen_ai_usage_input_tokens) AS INTEGER) AS input_tokens,
    CAST(sum(c.gen_ai_usage_output_tokens) AS INTEGER) AS output_tokens,
    CAST(sum(c.gen_ai_usage_cache_read_input_tokens) AS INTEGER) AS cache_read_tokens,
    CAST(COALESCE(sum(CASE WHEN c.subscription = 0 THEN c.cost_usd END), 0) AS REAL) AS cost_usd,
    CAST(COALESCE(sum(CASE WHEN c.subscription = 1 THEN c.cost_usd END), 0) AS REAL) AS subscription_usd,
    CAST(max(c.subscription) AS INTEGER) AS subscription,
    CAST(max(c.created_at) AS TEXT) AS last_at
FROM llm_call c
WHERE c.workspace_id = sqlc.arg(workspace_id) AND c.created_at >= sqlc.arg(since) AND c.refused = 0
GROUP BY 1, 2, c.gen_ai_provider_name, c.gen_ai_request_model
ORDER BY sum(c.gen_ai_usage_input_tokens + c.gen_ai_usage_output_tokens) DESC;

-- name: RefusalsSince :many
-- The calls each model refused for a limit since a time, and when it last did.
SELECT c.gen_ai_provider_name AS provider, CAST(count(*) AS INTEGER) AS refused, CAST(max(c.created_at) AS TEXT) AS last_at
FROM llm_call c
WHERE c.workspace_id = sqlc.arg(workspace_id) AND c.created_at >= sqlc.arg(since) AND c.refused = 1
GROUP BY c.gen_ai_provider_name;

-- name: SpendSince :many
SELECT CAST(substr(c.created_at, 1, 16) AS TEXT) AS minute, c.gen_ai_provider_name AS provider, CAST(COALESCE(j.name, '') AS TEXT) AS project,
    CAST(count(*) AS INTEGER) AS calls,
    CAST(sum(c.gen_ai_usage_input_tokens) AS INTEGER) AS input_tokens,
    CAST(sum(c.gen_ai_usage_output_tokens) AS INTEGER) AS output_tokens,
    CAST(COALESCE(sum(CASE WHEN c.subscription = 0 THEN c.cost_usd END), 0) AS REAL) AS cost_usd,
    CAST(COALESCE(sum(CASE WHEN c.subscription = 1 THEN c.cost_usd END), 0) AS REAL) AS subscription_usd,
    CAST(max(c.subscription) AS INTEGER) AS subscription
FROM llm_call c LEFT JOIN project j ON j.id = c.project_id
WHERE c.workspace_id = sqlc.arg(workspace_id) AND c.created_at >= sqlc.arg(since) AND c.refused = 0
GROUP BY minute, provider, project;


-- name: ListProcessModelCalls :many
SELECT l.gen_ai_provider_name, l.cost_usd, l.subscription, CAST(coalesce(c.local, 0) AS INTEGER) AS local
FROM llm_call l LEFT JOIN connection c ON c.id = l.connection_id WHERE l.process_id = ? AND l.refused = 0 ORDER BY l.id;


-- name: RecentRequestTokens :many
SELECT l.gen_ai_usage_input_tokens + l.gen_ai_usage_cache_read_input_tokens + l.gen_ai_usage_cache_creation_input_tokens AS tokens
FROM llm_call l JOIN process p ON p.id = l.process_id
WHERE l.workspace_id = sqlc.arg(workspace_id) AND l.refused = 0 AND (CAST(sqlc.arg(project_id) AS INTEGER) = 0 OR p.project_id = sqlc.arg(project_id))
    AND (CAST(sqlc.arg(command) AS TEXT) = '' OR p.command = sqlc.arg(command))
ORDER BY l.id DESC LIMIT 20;


-- name: ProcessSpeed :one
-- Only calls through deck's proxy: a CLI reports the time of its whole turn, tools and waits in it.
SELECT CAST(COALESCE(SUM(gen_ai_usage_output_tokens), 0) AS INTEGER) AS tokens, CAST(COALESCE(SUM(duration_ms), 0) AS INTEGER) AS ms,
    COUNT(*) AS calls
FROM llm_call WHERE process_id = ? AND connection_id IS NOT NULL AND duration_ms > 0 AND gen_ai_usage_output_tokens > 0;


-- name: PurgeOldLLMCalls :exec
DELETE FROM llm_call WHERE workspace_id = sqlc.arg(workspace_id) AND created_at < CAST(sqlc.arg(before) AS TEXT);


-- name: ProjectSpendSince :one
SELECT CAST(count(*) AS INTEGER) AS calls, CAST(COALESCE(sum(CASE WHEN subscription = 0 THEN cost_usd END), 0) AS REAL) AS cost_usd,
    CAST(COALESCE(max(created_at), '') AS TEXT) AS last_at
FROM llm_call WHERE project_id = sqlc.arg(project_id) AND created_at >= sqlc.arg(since) AND subscription = 0 AND refused = 0;


-- name: ModuleSpendSince :one
-- What a module's calls not refused used since a time: the tokens of every call, the dollars of those not on a subscription,
-- and how many paid calls of a connection not local had no price.
SELECT CAST(COALESCE(sum(l.gen_ai_usage_input_tokens + l.gen_ai_usage_output_tokens), 0) AS INTEGER) AS tokens,
    CAST(COALESCE(sum(CASE WHEN l.subscription = 0 THEN l.cost_usd END), 0) AS REAL) AS cost_usd,
    CAST(count(*) FILTER (WHERE l.cost_usd IS NULL AND l.subscription = 0 AND COALESCE(c.local, 0) = 0) AS INTEGER) AS unpriced
FROM llm_call l LEFT JOIN connection c ON c.id = l.connection_id
WHERE l.workspace_id = sqlc.arg(workspace_id) AND l.created_at >= sqlc.arg(since) AND l.project_id = sqlc.arg(project_id) AND l.refused = 0;


-- name: ListProjectHolds :many
-- The projects of a workspace with their pause, and whether the owner set one a daily budget, by the keys' prefixes given.
SELECT p.id, p.name, p.paused, p.paused_until,
    CAST(EXISTS (SELECT 1 FROM setting s WHERE s.workspace_id = p.workspace_id AND s.value != ''
        AND s.key IN (CAST(sqlc.arg(tokens_key) AS TEXT) || p.id, CAST(sqlc.arg(usd_key) AS TEXT) || p.id)) AS INTEGER) AS budgeted
FROM project p WHERE p.workspace_id = sqlc.arg(workspace_id) ORDER BY p.name;
