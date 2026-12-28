-- Homebox becomes one of several tools that an item can be in
ALTER TABLE homebox_item RENAME TO inventory_item;
ALTER TABLE homebox_thumbnail RENAME TO inventory_thumbnail;

-- tool: the ID of the one that the item is in, as INVENTORY_TOOL has it. Not every tool's IDs are UUIDs
ALTER TABLE inventory_item ALTER COLUMN item TYPE text, ADD COLUMN tool text NOT NULL DEFAULT 'homebox';
ALTER TABLE inventory_item ALTER COLUMN tool DROP DEFAULT;
ALTER TABLE inventory_thumbnail ALTER COLUMN photo TYPE text;

-- Which fields of a tool's items are shown, and so kept. A tool without a row shows its usual ones
CREATE TABLE inventory_fields (
    tool   text   PRIMARY KEY,
    fields text[] NOT NULL
);
INSERT INTO inventory_fields (tool, fields) SELECT 'homebox', fields FROM homebox;
DROP TABLE homebox;
