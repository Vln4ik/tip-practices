INSERT INTO notes(title,content,created_at)
SELECT CASE WHEN i%1000=0 THEN 'redis ' ELSE 'note ' END || i,
       repeat('body ',24), timestamptz '2025-01-01 00:00:00+00' + (i/4)*interval '1 second'
FROM generate_series(1,60000) AS i;
ANALYZE notes;
