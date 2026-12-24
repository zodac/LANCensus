CREATE TABLE room (
    id               bigint  PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    name             text    NOT NULL UNIQUE CHECK (name <> ''),
    from_environment boolean NOT NULL DEFAULT false
);

ALTER TABLE device ADD COLUMN room_id bigint REFERENCES room ON DELETE SET NULL;
