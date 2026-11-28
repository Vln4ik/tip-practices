CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
CREATE TABLE IF NOT EXISTS notes (
 id bigserial PRIMARY KEY, title text NOT NULL CHECK(length(btrim(title)) > 0),
 content text NOT NULL DEFAULT '', created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE IF NOT EXISTS note_events (
 id bigserial PRIMARY KEY, note_id bigint NOT NULL, operation text NOT NULL CHECK(operation IN ('create','patch','delete'))
);
