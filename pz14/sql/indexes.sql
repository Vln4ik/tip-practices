CREATE INDEX IF NOT EXISTS notes_keyset ON notes(created_at DESC, id DESC) INCLUDE(title);
CREATE INDEX IF NOT EXISTS notes_title_gin ON notes USING gin(to_tsvector('simple',title));
ANALYZE notes;
