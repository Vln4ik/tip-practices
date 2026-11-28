CREATE TABLE IF NOT EXISTS notes (
 id bigserial PRIMARY KEY,
 title text NOT NULL CHECK (length(btrim(title)) > 0),
 content text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS notes_title_idx ON notes(lower(title));
CREATE OR REPLACE FUNCTION note_touch() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN NEW.updated_at = clock_timestamp(); RETURN NEW; END $$;
DROP TRIGGER IF EXISTS notes_touch ON notes;
CREATE TRIGGER notes_touch BEFORE UPDATE ON notes FOR EACH ROW EXECUTE FUNCTION note_touch();
