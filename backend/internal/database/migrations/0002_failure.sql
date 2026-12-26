-- When the scans of a target failed, from the first to the last in a row. Time without any scan is in neither this nor coverage
-- target: as in coverage, or only an interface whose subnets weren't known, or empty if not even the interface was
CREATE TABLE failure (
    target       text        NOT NULL,
    failed_from  timestamptz NOT NULL,
    failed_until timestamptz NOT NULL CHECK (failed_until >= failed_from),
    PRIMARY KEY (target, failed_from)
);
