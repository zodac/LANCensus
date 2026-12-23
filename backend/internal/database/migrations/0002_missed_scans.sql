-- Successful scans of the target in a row that this MAC didn't answer, counted no further than OFFLINE_AFTER_MISSED_SCANS
ALTER TABLE mac_address ADD COLUMN missed integer NOT NULL DEFAULT 0;
