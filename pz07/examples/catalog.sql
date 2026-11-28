CREATE TABLE IF NOT EXISTS pz7_products (
    id integer PRIMARY KEY,
    title text NOT NULL
);

INSERT INTO pz7_products (id, title) VALUES (7, 'Справочник Go')
ON CONFLICT (id) DO NOTHING;
