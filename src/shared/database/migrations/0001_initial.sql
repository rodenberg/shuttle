-- 0001_initial.sql: the first schema of shuttle.

CREATE TABLE settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE connection_folders (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE,
    position INTEGER NOT NULL DEFAULT 0,
    collapsed INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);

CREATE TABLE connections (
    id TEXT PRIMARY KEY,
    folder_id TEXT REFERENCES connection_folders (id) ON DELETE SET NULL,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE,
    protocol TEXT NOT NULL CHECK (protocol IN ('sftp', 'ftp', 's3')),
    host TEXT NOT NULL DEFAULT '',
    port INTEGER NOT NULL DEFAULT 0,
    user_name TEXT NOT NULL DEFAULT '',
    authentication TEXT NOT NULL,
    remote_start_path TEXT NOT NULL DEFAULT '',
    local_start_path TEXT NOT NULL DEFAULT '',
    color TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    options TEXT NOT NULL DEFAULT '{}',
    maximum_transfers INTEGER NOT NULL DEFAULT 0,
    position INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    last_connected_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX connections_by_folder ON connections (folder_id, position);

CREATE TABLE bookmarks (
    id TEXT PRIMARY KEY,
    connection_id TEXT REFERENCES connections (id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    path TEXT NOT NULL,
    position INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);

CREATE TABLE session_tabs (
    id TEXT PRIMARY KEY,
    connection_id TEXT REFERENCES connections (id) ON DELETE CASCADE,
    quick_address TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL,
    local_path TEXT NOT NULL DEFAULT '',
    remote_path TEXT NOT NULL DEFAULT '',
    local_pane_hidden INTEGER NOT NULL DEFAULT 0,
    selected INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE connection_history (
    id TEXT PRIMARY KEY,
    connection_id TEXT REFERENCES connections (id) ON DELETE CASCADE,
    name TEXT NOT NULL DEFAULT '',
    protocol TEXT NOT NULL DEFAULT '',
    address TEXT NOT NULL,
    connected_at TEXT NOT NULL,
    disconnected_at TEXT NOT NULL DEFAULT '',
    bytes_uploaded INTEGER NOT NULL DEFAULT 0,
    bytes_downloaded INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX connection_history_by_date ON connection_history (connected_at);

CREATE TABLE trusted_certificates (
    id TEXT PRIMARY KEY,
    host TEXT NOT NULL,
    port INTEGER NOT NULL,
    fingerprint_sha256 TEXT NOT NULL,
    subject TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    trusted_at TEXT NOT NULL,
    UNIQUE (host, port, fingerprint_sha256)
);

CREATE TABLE transfer_batches (
    id TEXT PRIMARY KEY,
    connection_id TEXT REFERENCES connections (id) ON DELETE SET NULL,
    source_connection_id TEXT NOT NULL DEFAULT '',
    source_session_id TEXT NOT NULL DEFAULT '',
    session_id TEXT NOT NULL DEFAULT '',
    connection_name TEXT NOT NULL,
    direction TEXT NOT NULL CHECK (direction IN ('upload', 'download', 'copy')),
    source_root TEXT NOT NULL,
    destination_root TEXT NOT NULL,
    origin TEXT NOT NULL,
    conflict_policy TEXT NOT NULL,
    conflict_decision TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);

CREATE TABLE transfers (
    id TEXT PRIMARY KEY,
    batch_id TEXT NOT NULL REFERENCES transfer_batches (id) ON DELETE CASCADE,
    local_path TEXT NOT NULL,
    remote_path TEXT NOT NULL,
    size_bytes INTEGER NOT NULL DEFAULT 0,
    transferred_bytes INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    source_modified_at TEXT NOT NULL DEFAULT '',
    resume_state TEXT NOT NULL DEFAULT '{}',
    verification TEXT NOT NULL DEFAULT '',
    failure_kind TEXT NOT NULL DEFAULT '',
    failure_message TEXT NOT NULL DEFAULT '',
    failure_detail TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL,
    queued_at TEXT NOT NULL,
    started_at TEXT NOT NULL DEFAULT '',
    finished_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX transfers_by_status ON transfers (status, position);
CREATE INDEX transfers_by_batch ON transfers (batch_id);

CREATE TABLE remote_edits (
    id TEXT PRIMARY KEY,
    connection_id TEXT NOT NULL DEFAULT '',
    session_id TEXT NOT NULL DEFAULT '',
    remote_path TEXT NOT NULL,
    local_path TEXT NOT NULL,
    remote_size INTEGER NOT NULL,
    remote_modified_at TEXT NOT NULL,
    opened_at TEXT NOT NULL,
    last_uploaded_at TEXT NOT NULL DEFAULT '',
    UNIQUE (session_id, remote_path)
);

CREATE TABLE notification_history (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    session_tab_id TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    read_at TEXT NOT NULL DEFAULT ''
);
