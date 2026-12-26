-- The data model of .claude/spec/scanning.md

CREATE TABLE device_type (
    id     bigint PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    name   text   NOT NULL UNIQUE CHECK (name <> ''),
    icon   text   NOT NULL,
    colour text   NOT NULL
);

CREATE TABLE owner (
    id     bigint PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    name   text   NOT NULL UNIQUE CHECK (name <> ''),
    colour text   NOT NULL
);

CREATE TABLE room (
    id     bigint PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    name   text   NOT NULL UNIQUE CHECK (name <> ''),
    colour text   NOT NULL
);

-- vendor_name: what to show instead of the vendors of the device's MACs, which each scan looks up again. Empty: show those
-- muted: no notification is ever about this device
-- offline_alert: what became of the notification that the device is offline. skipped: there was a reason not to send it, so its
-- return isn't told either
CREATE TABLE device (
    id             bigint      PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    name           text        NOT NULL DEFAULT '',
    vendor_name    text        NOT NULL DEFAULT '',
    device_type_id bigint      REFERENCES device_type ON DELETE SET NULL,
    owner_id       bigint      REFERENCES owner ON DELETE SET NULL,
    room_id        bigint      REFERENCES room ON DELETE SET NULL,
    notes          text        NOT NULL DEFAULT '',
    known          boolean     NOT NULL DEFAULT false,
    muted          boolean     NOT NULL DEFAULT false,
    offline_alert  text        NOT NULL DEFAULT 'none' CHECK (offline_alert IN ('none', 'skipped', 'sent')),
    created_at     timestamptz NOT NULL DEFAULT now()
);

-- first_seen and last_seen are null for a MAC added by hand and never seen
-- tracked_from: when the scans here first saw the MAC. Uptime counts from then: first_seen can come from a backup, which has no presence
CREATE TABLE device_mac (
    mac          macaddr PRIMARY KEY,
    device_id    bigint  NOT NULL REFERENCES device ON DELETE CASCADE,
    vendor       text    NOT NULL DEFAULT '',
    dns_name     text    NOT NULL DEFAULT '',
    first_seen   timestamptz,
    last_seen    timestamptz,
    tracked_from timestamptz,
    CHECK ((first_seen IS NULL) = (last_seen IS NULL)),
    CHECK (last_seen >= first_seen)
);
CREATE INDEX ON device_mac (device_id);

-- One address for each target that has seen the MAC: a router often answers on several subnets with the same one
-- missed: successful scans of the target in a row that this MAC didn't answer, counted no further than OFFLINE_AFTER_MISSED_SCANS
CREATE TABLE mac_address (
    mac       macaddr     NOT NULL REFERENCES device_mac ON DELETE CASCADE,
    target    text        NOT NULL,
    ip        inet        NOT NULL CHECK (family(ip) = 4),
    last_seen timestamptz NOT NULL,
    missed    integer     NOT NULL DEFAULT 0,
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
-- The device list asks for the last day of presence every minute, and there can be a year of it
CREATE INDEX presence_ended ON presence (online_until) WHERE online_until IS NOT NULL;

CREATE TABLE coverage (
    target        text        NOT NULL,
    covered_from  timestamptz NOT NULL,
    covered_until timestamptz NOT NULL CHECK (covered_until >= covered_from),
    PRIMARY KEY (target, covered_from)
);

-- Who is signed in. The id is the SHA-256 hash of the cookie, so that a copy of the database lets nobody in
CREATE TABLE session (
    id           bytea       PRIMARY KEY,
    issuer       text        NOT NULL,
    subject      text        NOT NULL,
    display_name text        NOT NULL,
    role         text        NOT NULL CHECK (role IN ('viewer', 'admin')),
    expires_at   timestamptz NOT NULL
);

-- What scripts use the API with, instead of signing in. It is kept as it is, and not as a hash, as the Settings page can show it again
CREATE TABLE api_key (
    once  boolean PRIMARY KEY DEFAULT true CHECK (once),
    value text    NOT NULL CHECK (value <> '')
);

-- DEVICE_TYPES, OWNERS and ROOMS only fill a new database. This has a row once they did
CREATE TABLE seeded (
    once boolean     PRIMARY KEY DEFAULT true CHECK (once),
    at   timestamptz NOT NULL DEFAULT now()
);

-- When to scan: a length of time such as 5m, or a cron schedule. SCAN_INTERVAL only fills it once
CREATE TABLE scanning (
    once     boolean PRIMARY KEY DEFAULT true CHECK (once),
    interval text    NOT NULL
);

-- Where notifications go and what they are about. APPRISE_URL, APPRISE_TAG, NOTIFY_EVENTS and NOTIFY_OFFLINE_HOURS only fill it once
CREATE TABLE notification (
    once          boolean PRIMARY KEY DEFAULT true CHECK (once),
    url           text    NOT NULL, -- empty: notifications are off
    tag           text    NOT NULL,
    events        text[]  NOT NULL,
    offline_hours integer NOT NULL CHECK (offline_hours > 0)
);
