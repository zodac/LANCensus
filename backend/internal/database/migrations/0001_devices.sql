-- The data model of .claude/spec/scanning.md. The session table comes with sign-in.

CREATE TABLE category (
    id               bigint  PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    name             text    NOT NULL UNIQUE CHECK (name <> ''),
    icon             text    NOT NULL,
    colour           text    NOT NULL,
    from_environment boolean NOT NULL DEFAULT false
);

CREATE TABLE owner (
    id               bigint  PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    name             text    NOT NULL UNIQUE CHECK (name <> ''),
    from_environment boolean NOT NULL DEFAULT false
);

CREATE TABLE device (
    id          bigint      PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    name        text        NOT NULL DEFAULT '',
    category_id bigint      REFERENCES category ON DELETE SET NULL,
    owner_id    bigint      REFERENCES owner ON DELETE SET NULL,
    notes       text        NOT NULL DEFAULT '',
    known       boolean     NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- first_seen and last_seen are null for a MAC added by hand and never seen
CREATE TABLE device_mac (
    mac        macaddr PRIMARY KEY,
    device_id  bigint  NOT NULL REFERENCES device ON DELETE CASCADE,
    vendor     text    NOT NULL DEFAULT '',
    dns_name   text    NOT NULL DEFAULT '',
    first_seen timestamptz,
    last_seen  timestamptz,
    CHECK ((first_seen IS NULL) = (last_seen IS NULL)),
    CHECK (last_seen >= first_seen)
);
CREATE INDEX ON device_mac (device_id);

-- One address for each target that has seen the MAC: a router often answers on several subnets with the same one
CREATE TABLE mac_address (
    mac       macaddr     NOT NULL REFERENCES device_mac ON DELETE CASCADE,
    target    text        NOT NULL,
    ip        inet        NOT NULL CHECK (family(ip) = 4),
    last_seen timestamptz NOT NULL,
    PRIMARY KEY (mac, target)
);

CREATE TABLE presence (
    mac          macaddr     NOT NULL REFERENCES device_mac ON DELETE CASCADE,
    online_from  timestamptz NOT NULL,
    online_until timestamptz CHECK (online_until >= online_from),
    PRIMARY KEY (mac, online_from)
);
-- A MAC can't be online twice at once
CREATE UNIQUE INDEX presence_open ON presence (mac) WHERE online_until IS NULL;

CREATE TABLE coverage (
    target        text        NOT NULL,
    covered_from  timestamptz NOT NULL,
    covered_until timestamptz NOT NULL CHECK (covered_until >= covered_from),
    PRIMARY KEY (target, covered_from)
);
