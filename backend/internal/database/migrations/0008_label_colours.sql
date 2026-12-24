-- Owners and rooms have a colour too. Those that exist get the usual ones in turn
ALTER TABLE owner ADD COLUMN colour text NOT NULL DEFAULT '';
ALTER TABLE room ADD COLUMN colour text NOT NULL DEFAULT '';

UPDATE owner SET colour = (ARRAY['sky', 'violet', 'amber', 'green', 'pink', 'teal', 'orange', 'indigo', 'lime', 'red'])[1 + n % 10]
FROM (SELECT id, row_number() OVER (ORDER BY id) - 1 AS n FROM owner) o WHERE o.id = owner.id;
UPDATE room SET colour = (ARRAY['sky', 'violet', 'amber', 'green', 'pink', 'teal', 'orange', 'indigo', 'lime', 'red'])[1 + n % 10]
FROM (SELECT id, row_number() OVER (ORDER BY id) - 1 AS n FROM room) r WHERE r.id = room.id;

ALTER TABLE owner ALTER COLUMN colour DROP DEFAULT;
ALTER TABLE room ALTER COLUMN colour DROP DEFAULT;
