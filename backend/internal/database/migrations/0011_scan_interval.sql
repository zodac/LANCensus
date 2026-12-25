-- When to scan: a length of time such as 5m, or a cron schedule. SCAN_INTERVAL only fills it once
CREATE TABLE scanning (
    once     boolean PRIMARY KEY DEFAULT true CHECK (once),
    interval text    NOT NULL
);
