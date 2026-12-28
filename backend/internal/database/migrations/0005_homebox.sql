-- Which fields of an item in Homebox are shown, and so kept. A custom one is "custom:" and its name
CREATE TABLE homebox (
    once   boolean PRIMARY KEY DEFAULT true CHECK (once),
    fields text[]  NOT NULL
);
INSERT INTO homebox (fields) VALUES ('{description,location,manufacturer,modelNumber,notes}');

-- The item that a device is linked to, with a copy of what is shown of it
-- fetched_at: when that was read. Null: it has to be read again, as after a restore or when other fields were chosen
CREATE TABLE homebox_item (
    device_id  bigint      PRIMARY KEY REFERENCES device ON DELETE CASCADE,
    item       uuid        NOT NULL,
    content    jsonb       NOT NULL DEFAULT '{"name": "", "values": [], "photos": [], "documents": []}',
    fetched_at timestamptz
);

CREATE TABLE homebox_thumbnail (
    device_id bigint NOT NULL REFERENCES homebox_item ON DELETE CASCADE,
    photo     uuid   NOT NULL,
    content   bytea  NOT NULL,
    PRIMARY KEY (device_id, photo)
);
