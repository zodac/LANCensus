-- Who is signed in. The id is the SHA-256 hash of the cookie, so that a copy of the database lets nobody in
CREATE TABLE session (
    id           bytea       PRIMARY KEY,
    issuer       text        NOT NULL,
    subject      text        NOT NULL,
    display_name text        NOT NULL,
    role         text        NOT NULL CHECK (role IN ('viewer', 'admin')),
    expires_at   timestamptz NOT NULL
);
