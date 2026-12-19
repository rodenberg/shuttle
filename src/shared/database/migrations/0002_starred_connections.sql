-- 0002_starred_connections.sql: connections the user starred.

ALTER TABLE connections ADD COLUMN starred INTEGER NOT NULL DEFAULT 0;
