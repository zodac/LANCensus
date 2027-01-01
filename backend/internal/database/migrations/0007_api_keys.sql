-- There can be a key that only reads beside the one that may do everything, which is what the key so far is
ALTER TABLE api_key DROP COLUMN once, ADD COLUMN access text NOT NULL DEFAULT 'read-write' CHECK (access IN ('read-only', 'read-write'));
ALTER TABLE api_key ALTER COLUMN access DROP DEFAULT, ADD PRIMARY KEY (access);
