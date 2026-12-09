-- +goose Up
-- The schema of migrations 1 to 90, the last of v0.3.2; a base of before 90 does not take it.

CREATE TABLE workspace (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL
);

CREATE TABLE project (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'enabled',
    paused INTEGER NOT NULL DEFAULT 0,
    builtin INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    imported_from TEXT NOT NULL DEFAULT '', untrusted TEXT NOT NULL DEFAULT '',
    UNIQUE (workspace_id, name)
);

CREATE TABLE "trigger" (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    command TEXT NOT NULL,
    kind TEXT NOT NULL,
    spec TEXT NOT NULL DEFAULT '',
    params TEXT NOT NULL DEFAULT '{}',
    next_run_at TEXT,
    paused INTEGER NOT NULL DEFAULT 0,
    skip_missed INTEGER NOT NULL DEFAULT 0,
    last_process_id INTEGER REFERENCES process(id) ON DELETE SET NULL
);

CREATE TABLE process (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    command TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'agent',
    state TEXT NOT NULL,
    provider TEXT NOT NULL DEFAULT '',
    session_id TEXT NOT NULL DEFAULT '',
    input TEXT NOT NULL DEFAULT '{}',
    result TEXT NOT NULL DEFAULT '',
    not_by_schema INTEGER NOT NULL DEFAULT 0,
    error TEXT NOT NULL DEFAULT '',
    start_note TEXT NOT NULL DEFAULT '',
    parent_id INTEGER REFERENCES process(id) ON DELETE SET NULL,
    depth INTEGER NOT NULL DEFAULT 1,
    trigger_id INTEGER REFERENCES "trigger"(id) ON DELETE SET NULL,
    retry_key TEXT NOT NULL DEFAULT '',
    manifest_revision INTEGER NOT NULL DEFAULT 0,
    trial INTEGER NOT NULL DEFAULT 0,
    folder TEXT NOT NULL DEFAULT '',
    pgid INTEGER NOT NULL DEFAULT 0,
    ceiling_ms INTEGER NOT NULL DEFAULT 0,
    deadline_ms INTEGER,
    output_ms INTEGER NOT NULL DEFAULT 0,
    silent_since_ms INTEGER,
    wait_until_ms INTEGER,
    wait_message TEXT NOT NULL DEFAULT '',
    wait_fresh INTEGER NOT NULL DEFAULT 0,
    started_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    finished_at TEXT,
    alone INTEGER NOT NULL DEFAULT 0,
    dismissed INTEGER NOT NULL DEFAULT 0,
    reopened_at TEXT,
    error_type TEXT NOT NULL DEFAULT '',
    error_details TEXT NOT NULL DEFAULT '',
    follows_id INTEGER,
    again TEXT NOT NULL DEFAULT ''
, allows TEXT NOT NULL DEFAULT '[]', wrote INTEGER NOT NULL DEFAULT 0, submitted_at TEXT, wait_reason TEXT NOT NULL DEFAULT '', wait_on TEXT NOT NULL DEFAULT '', wait_silence TEXT NOT NULL DEFAULT '', read_untrusted TEXT NOT NULL DEFAULT '', holds_valued INTEGER NOT NULL DEFAULT 0, opens TEXT NOT NULL DEFAULT '');

CREATE INDEX process_project ON process (project_id);

CREATE INDEX process_open ON process (state) WHERE finished_at IS NULL;

CREATE INDEX process_retry ON process (project_id, command, retry_key) WHERE retry_key != '';

CREATE TABLE process_remark (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    process_id INTEGER NOT NULL REFERENCES process(id) ON DELETE CASCADE,
    text TEXT NOT NULL,
    created_at TEXT NOT NULL,
    delivered_at TEXT,
    author TEXT NOT NULL DEFAULT 'owner'
);

CREATE INDEX process_remark_process ON process_remark (process_id) WHERE delivered_at IS NULL;

CREATE TABLE folder_lock (
    path TEXT PRIMARY KEY,
    process_id INTEGER NOT NULL REFERENCES process(id) ON DELETE CASCADE
);

CREATE TABLE record (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    collection TEXT NOT NULL,
    key TEXT NOT NULL,
    data TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    process_id INTEGER,
    UNIQUE (project_id, collection, key)
);

CREATE TABLE record_snapshot (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    collection TEXT NOT NULL,
    from_revision INTEGER NOT NULL,
    revision INTEGER NOT NULL,
    records TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE INDEX record_snapshot_from ON record_snapshot (project_id, collection, from_revision);

CREATE TABLE document_revision (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    document_id INTEGER NOT NULL REFERENCES document(id) ON DELETE CASCADE,
    n INTEGER NOT NULL,
    text TEXT NOT NULL,
    author TEXT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (document_id, n)
);

CREATE TABLE file (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    owner_kind TEXT NOT NULL,
    owner_id INTEGER NOT NULL,
    name TEXT NOT NULL,
    type TEXT NOT NULL DEFAULT '',
    size INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    process_id INTEGER
, thumb_id INTEGER, width INTEGER NOT NULL DEFAULT 0, height INTEGER NOT NULL DEFAULT 0, color TEXT NOT NULL DEFAULT '');

CREATE INDEX file_owner ON file (owner_kind, owner_id);

CREATE TABLE tool_call (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    project_id INTEGER REFERENCES project(id) ON DELETE CASCADE,
    process_id INTEGER REFERENCES process(id) ON DELETE SET NULL,
    actor TEXT NOT NULL DEFAULT '',
    caller TEXT NOT NULL DEFAULT '',
    tool TEXT NOT NULL,
    need TEXT NOT NULL,
    outcome TEXT NOT NULL,
    params TEXT NOT NULL DEFAULT '',
    external_id TEXT NOT NULL DEFAULT '',
    error TEXT NOT NULL DEFAULT '',
    ask_id INTEGER REFERENCES ask(id) ON DELETE SET NULL,
    run TEXT NOT NULL DEFAULT '',
    result TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
, subject TEXT NOT NULL DEFAULT '', count INTEGER NOT NULL DEFAULT 1);

CREATE INDEX tool_call_ask ON tool_call (ask_id) WHERE ask_id IS NOT NULL;

CREATE INDEX tool_call_outcome ON tool_call (outcome);

CREATE INDEX tool_call_workspace ON tool_call (workspace_id, id);

CREATE INDEX tool_call_process ON tool_call (process_id);

CREATE TABLE health (
    subject TEXT NOT NULL,
    workspace_id INTEGER REFERENCES workspace(id) ON DELETE CASCADE,
    project_id INTEGER REFERENCES project(id) ON DELETE CASCADE,
    status TEXT NOT NULL,
    error TEXT NOT NULL DEFAULT '',
    version TEXT NOT NULL DEFAULT '',
    verdict TEXT NOT NULL DEFAULT '',
    speed REAL NOT NULL DEFAULT 0,
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    seen_at TEXT
);

CREATE UNIQUE INDEX health_subject ON health (coalesce(workspace_id, 0), subject);

CREATE TABLE setting (
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    key TEXT NOT NULL,
    value TEXT NOT NULL,
    PRIMARY KEY (workspace_id, key)
);

CREATE TABLE mark (
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    project_id INTEGER REFERENCES project(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    value TEXT NOT NULL,
    PRIMARY KEY (workspace_id, name)
);

CREATE TABLE automation_token (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    hash TEXT NOT NULL UNIQUE,
    commands TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    revoked_at TEXT
, trusted INTEGER NOT NULL DEFAULT 0, rights TEXT NOT NULL DEFAULT '[]');

CREATE TABLE mcp_tool (
    project_id INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    server TEXT NOT NULL,
    spec TEXT NOT NULL,
    name TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    input TEXT NOT NULL DEFAULT '{}',
    fingerprint TEXT NOT NULL,
    listed INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (project_id, server, name)
);

CREATE TABLE feed (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    project_id INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('note', 'change')),
    author TEXT NOT NULL,
    text TEXT NOT NULL,
    screen TEXT NOT NULL DEFAULT '',
    record_id INTEGER,
    actions TEXT NOT NULL DEFAULT '[]',
    command TEXT NOT NULL DEFAULT '',
    params TEXT NOT NULL DEFAULT '{}',
    document_id INTEGER REFERENCES document(id) ON DELETE SET NULL,
    revision INTEGER NOT NULL DEFAULT 0,
    undone_at TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    for_master INTEGER NOT NULL DEFAULT 0,
    read_at TEXT,
    process_id INTEGER,
    repeats INTEGER NOT NULL DEFAULT 1
, cause TEXT NOT NULL DEFAULT '', parts TEXT NOT NULL DEFAULT '[]', line_id INTEGER REFERENCES feed(id) ON DELETE CASCADE, what TEXT NOT NULL DEFAULT '');

CREATE INDEX feed_workspace ON feed (workspace_id, kind, id);

CREATE TABLE chat_session (
    topic_id INTEGER NOT NULL REFERENCES chat_topic(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    session_id TEXT NOT NULL,
    seen INTEGER NOT NULL DEFAULT 0,
    memory TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (topic_id, provider)
);

CREATE TABLE chat_message (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    topic_id INTEGER NOT NULL REFERENCES chat_topic(id) ON DELETE CASCADE,
    role TEXT NOT NULL,
    text TEXT NOT NULL,
    context TEXT NOT NULL DEFAULT '',
    process_id INTEGER NOT NULL DEFAULT 0,
    retry_key TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
, block TEXT NOT NULL DEFAULT '', answer TEXT NOT NULL DEFAULT '', answered_at TEXT);

CREATE INDEX chat_message_topic ON chat_message (topic_id, id);

CREATE INDEX chat_message_process ON chat_message (process_id);

CREATE TABLE "llm_call" (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    project_id INTEGER REFERENCES project(id) ON DELETE SET NULL,
    process_id INTEGER REFERENCES process(id) ON DELETE SET NULL,
    command TEXT NOT NULL DEFAULT '',
    gen_ai_provider_name TEXT NOT NULL,
    gen_ai_request_model TEXT NOT NULL DEFAULT '',
    gen_ai_response_model TEXT NOT NULL DEFAULT '',
    gen_ai_usage_input_tokens INTEGER NOT NULL DEFAULT 0,
    gen_ai_usage_output_tokens INTEGER NOT NULL DEFAULT 0,
    gen_ai_usage_cache_read_input_tokens INTEGER NOT NULL DEFAULT 0,
    gen_ai_usage_cache_creation_input_tokens INTEGER NOT NULL DEFAULT 0,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    cost_usd REAL,
    created_at TEXT NOT NULL,
    connection_id INTEGER REFERENCES connection(id) ON DELETE SET NULL,
    session_cost_usd REAL,
    subscription INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX llm_call_process ON llm_call (process_id);

CREATE INDEX llm_call_workspace ON llm_call (workspace_id, created_at);

CREATE TABLE "ask" (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    project_id INTEGER REFERENCES project(id) ON DELETE CASCADE,
    process_id INTEGER REFERENCES process(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    text TEXT NOT NULL,
    payload TEXT NOT NULL DEFAULT '{}',
    answer TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL DEFAULT 'open',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    answered_at TEXT,
    expires_at TEXT,
    delivered_at TEXT,
    unheard_at TEXT
, shown_at TEXT);

CREATE INDEX ask_process ON ask (process_id, state);

CREATE INDEX ask_workspace ON ask (workspace_id, state);

CREATE TABLE connection (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    api TEXT NOT NULL DEFAULT 'openai',
    url TEXT NOT NULL,
    key_secret TEXT NOT NULL DEFAULT '',
    local INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')), node_id INTEGER, agent TEXT NOT NULL DEFAULT '',
    UNIQUE (workspace_id, name)
);

CREATE TABLE model (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    connection_id INTEGER NOT NULL REFERENCES connection(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    model TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'text',
    agent TEXT NOT NULL DEFAULT '',
    input_usd REAL,
    output_usd REAL,
    call_usd REAL,
    free INTEGER NOT NULL DEFAULT 0,
    options TEXT NOT NULL DEFAULT '{}',
    check_minutes INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    unit TEXT NOT NULL DEFAULT 'token',
    subscription INTEGER NOT NULL DEFAULT 0, tpm INTEGER NOT NULL DEFAULT 0, context INTEGER NOT NULL DEFAULT 0, project_id INTEGER, tools INTEGER NOT NULL DEFAULT 0,
    UNIQUE (workspace_id, name)
);

CREATE INDEX model_connection ON model (connection_id);

CREATE TABLE assignment (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    project_id INTEGER REFERENCES project(id) ON DELETE CASCADE,
    command TEXT NOT NULL DEFAULT '',
    role TEXT NOT NULL,
    models TEXT NOT NULL DEFAULT '[]'
);

CREATE UNIQUE INDEX assignment_place ON assignment (workspace_id, coalesce(project_id, 0), command, role);

CREATE INDEX llm_call_connection ON llm_call (connection_id, created_at);

CREATE UNIQUE INDEX trigger_identity ON "trigger" (project_id, command, kind, spec);

CREATE TABLE "document" (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    project_id INTEGER REFERENCES project(id) ON DELETE CASCADE,
    record_id INTEGER,
    kind TEXT NOT NULL,
    name TEXT NOT NULL,
    current INTEGER NOT NULL DEFAULT 0,
    deleted_at TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE UNIQUE INDEX document_name ON document (workspace_id, coalesce(project_id, 0), coalesce(record_id, 0), name);

CREATE TABLE "chat_topic" (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    archived INTEGER NOT NULL DEFAULT 0,
    deleted_at TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    model TEXT NOT NULL DEFAULT ''
, lang TEXT NOT NULL DEFAULT '', again_provider TEXT NOT NULL DEFAULT '', again_note TEXT NOT NULL DEFAULT '', again_follows INTEGER NOT NULL DEFAULT 0);

CREATE INDEX chat_topic_workspace ON chat_topic (workspace_id, updated_at);

CREATE TABLE outbox (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    kind TEXT NOT NULL,
    ref INTEGER NOT NULL,
    tries INTEGER NOT NULL DEFAULT 0,
    error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    path TEXT NOT NULL DEFAULT ''
);

-- +goose StatementBegin
CREATE TRIGGER file_gone AFTER DELETE ON file BEGIN
    INSERT INTO outbox (kind, ref) VALUES ('file', OLD.id);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER process_closed AFTER UPDATE OF finished_at ON process
WHEN OLD.finished_at IS NULL AND NEW.finished_at IS NOT NULL BEGIN
    INSERT INTO outbox (kind, ref) VALUES ('closed', NEW.id);
END;
-- +goose StatementEnd

CREATE INDEX document_lookup ON document (workspace_id, project_id, name);

CREATE TABLE record_mark (
    project_id INTEGER PRIMARY KEY,
    n INTEGER NOT NULL DEFAULT 0
);

-- +goose StatementBegin
CREATE TRIGGER record_added AFTER INSERT ON record BEGIN
    INSERT INTO record_mark (project_id, n) VALUES (NEW.project_id, 1) ON CONFLICT (project_id) DO UPDATE SET n = n + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER record_changed AFTER UPDATE ON record BEGIN
    INSERT INTO record_mark (project_id, n) VALUES (NEW.project_id, 1) ON CONFLICT (project_id) DO UPDATE SET n = n + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER record_gone AFTER DELETE ON record BEGIN
    INSERT INTO record_mark (project_id, n) VALUES (OLD.project_id, 1) ON CONFLICT (project_id) DO UPDATE SET n = n + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER project_gone AFTER DELETE ON project BEGIN
    INSERT INTO outbox (kind, ref) VALUES ('project', OLD.id);
END;
-- +goose StatementEnd

CREATE INDEX process_follows ON process (follows_id) WHERE follows_id IS NOT NULL;

CREATE TABLE picture (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    slot TEXT NOT NULL,
    theme TEXT NOT NULL DEFAULT '',
    scheme TEXT NOT NULL,
    file_id INTEGER NOT NULL,
    thumb_id INTEGER,
    color TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')), drawn_in TEXT NOT NULL DEFAULT '',
    UNIQUE (project_id, slot, theme, scheme)
);

-- +goose StatementBegin
CREATE TRIGGER picture_gone AFTER DELETE ON picture BEGIN
    DELETE FROM file WHERE owner_kind = 'picture' AND owner_id = OLD.id;
END;
-- +goose StatementEnd

CREATE TABLE layout (
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    device TEXT NOT NULL,
    columns INTEGER NOT NULL,
    cards TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (workspace_id, device, columns)
);

CREATE INDEX process_finished ON process (finished_at) WHERE state = 'done';

CREATE INDEX feed_line ON feed (line_id) WHERE line_id IS NOT NULL;

CREATE INDEX feed_run ON feed (process_id, project_id) WHERE kind = 'change' AND line_id IS NULL AND undone_at IS NULL;

CREATE TABLE passkey (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    rp_id TEXT NOT NULL,
    credential_id BLOB NOT NULL UNIQUE,
    user_handle BLOB NOT NULL,
    credential TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    seen_at TEXT,
    revoked_at TEXT
);

CREATE TABLE "device" (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('browser', 'node')),
    name TEXT NOT NULL,
    passkey_id INTEGER REFERENCES passkey(id),
    mark TEXT UNIQUE,
    push_endpoint TEXT UNIQUE,
    push_p256dh TEXT NOT NULL DEFAULT '',
    push_auth TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    seen_at TEXT,
    revoked_at TEXT
);

CREATE TABLE "session" (
    hash TEXT PRIMARY KEY,
    device_id INTEGER NOT NULL REFERENCES "device"(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    seen_at TEXT NOT NULL,
    settled INTEGER NOT NULL DEFAULT 1
);

CREATE INDEX session_device ON session (device_id);

CREATE INDEX device_passkey ON device (passkey_id);

CREATE TABLE "project_folder" (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    path TEXT NOT NULL,
    node_id INTEGER NOT NULL DEFAULT 0,
    repo INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (project_id, name, node_id),
    UNIQUE (project_id, path, node_id)
);

CREATE INDEX process_parent ON process (parent_id) WHERE parent_id IS NOT NULL;

CREATE VIRTUAL TABLE memory_fts USING fts5(kind UNINDEXED, body, tokenize = 'trigram remove_diacritics 1');

-- +goose StatementBegin
CREATE TRIGGER memory_fts_document AFTER UPDATE OF current, deleted_at, name, kind ON document BEGIN
    DELETE FROM memory_fts WHERE rowid = NEW.id;
    INSERT INTO memory_fts (rowid, kind, body)
    SELECT NEW.id, k.kind, replace(replace(NEW.name || char(10) || r.text, 'ё', 'е'), 'Ё', 'Е') FROM document_revision r, (SELECT CASE
        WHEN NEW.kind IN ('memory', 'skill') THEN NEW.kind
        WHEN NEW.name GLOB 'topics/*/summary.md' AND EXISTS (SELECT 1 FROM project WHERE id = NEW.project_id AND builtin = 1)
            THEN 'summary' END AS kind) k
    WHERE r.document_id = NEW.id AND r.n = NEW.current AND NEW.deleted_at IS NULL AND k.kind IS NOT NULL;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER memory_fts_document_gone AFTER DELETE ON document BEGIN
    DELETE FROM memory_fts WHERE rowid = OLD.id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER memory_fts_process AFTER UPDATE OF finished_at, command, error, error_type, result ON process BEGIN
    DELETE FROM memory_fts WHERE rowid = -NEW.id;
    INSERT INTO memory_fts (rowid, kind, body)
    SELECT -NEW.id, 'process', replace(replace(NEW.command || char(10) || trim(NEW.error_type || ' ' || NEW.error || ' ' || substr(NEW.result, 1, 2000)), 'ё', 'е'), 'Ё', 'Е')
    WHERE NEW.finished_at IS NOT NULL;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER memory_fts_process_new AFTER INSERT ON process WHEN NEW.finished_at IS NOT NULL BEGIN
    INSERT INTO memory_fts (rowid, kind, body)
    VALUES (-NEW.id, 'process', replace(replace(NEW.command || char(10) || trim(NEW.error_type || ' ' || NEW.error || ' ' || substr(NEW.result, 1, 2000)), 'ё', 'е'), 'Ё', 'Е'));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER memory_fts_process_gone AFTER DELETE ON process BEGIN
    DELETE FROM memory_fts WHERE rowid = -OLD.id;
END;
-- +goose StatementEnd

CREATE TABLE memory_read (
    document_id INTEGER PRIMARY KEY REFERENCES document(id) ON DELETE CASCADE,
    reads INTEGER NOT NULL DEFAULT 0,
    last_read_at TEXT NOT NULL
);

CREATE TABLE ask_unheard (
    ask_id INTEGER PRIMARY KEY REFERENCES ask(id) ON DELETE CASCADE
);

CREATE INDEX process_topic ON process (project_id, json_extract(input, '$.topic'));

CREATE INDEX process_episode ON process (finished_at) WHERE trial = 0;

CREATE INDEX chat_message_owner ON chat_message (created_at) WHERE role = 'owner';

CREATE TABLE process_read (
    process_id INTEGER NOT NULL REFERENCES process(id) ON DELETE CASCADE,
    document_id INTEGER NOT NULL REFERENCES document(id) ON DELETE CASCADE,
    revision INTEGER NOT NULL,
    PRIMARY KEY (process_id, document_id)
) WITHOUT ROWID;

CREATE INDEX process_read_document ON process_read(document_id);

CREATE TABLE right_grant (
    project_id INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    who TEXT NOT NULL DEFAULT '',
    subject TEXT NOT NULL,
    answer TEXT NOT NULL CHECK (answer IN ('always', 'no')),
    print TEXT NOT NULL DEFAULT '',
    device_id INTEGER REFERENCES device(id) ON DELETE SET NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (project_id, name, who, subject)
);

CREATE INDEX tool_call_project ON tool_call (project_id, created_at);

INSERT INTO workspace (id, name) VALUES (1, 'default');
INSERT INTO connection (id, workspace_id, name, api, url, local, agent) VALUES
    (1, 1, 'whisper', 'raw', 'http://127.0.0.1:8178/inference', 1, ''),
    (2, 1, 'claude-code', 'cli', '', 0, 'claude-code'),
    (3, 1, 'codex', 'cli', '', 0, 'codex'),
    (4, 1, 'searxng', 'raw', 'http://searxng:8080', 1, '');
INSERT INTO model (id, workspace_id, connection_id, name, model, kind, free, options) VALUES
    (1, 1, 1, 'whisper', 'whisper', 'stt', 1, '{"language": "auto"}'),
    (2, 1, 4, 'searxng', 'searxng', 'search', 1, '{}');
INSERT INTO assignment (id, workspace_id, command, role, models) VALUES
    (1, 1, '', 'stt', '["whisper"]'),
    (2, 1, '', 'search', '["searxng"]');
