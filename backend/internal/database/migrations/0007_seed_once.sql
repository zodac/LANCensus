-- CATEGORIES, OWNERS and ROOMS only fill a new database. This has a row once they did
CREATE TABLE seeded (
    once boolean     PRIMARY KEY DEFAULT true CHECK (once),
    at   timestamptz NOT NULL DEFAULT now()
);

-- Every version before this one made its categories at startup, so a database that has some isn't new
INSERT INTO seeded (once) SELECT true WHERE EXISTS (SELECT FROM category);

ALTER TABLE category DROP COLUMN from_environment;
ALTER TABLE owner DROP COLUMN from_environment;
ALTER TABLE room DROP COLUMN from_environment;
