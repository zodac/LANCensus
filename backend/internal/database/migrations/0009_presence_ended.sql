-- The device list asks for the last day of presence every minute, and there can be a year of it. Open presence has presence_open
CREATE INDEX presence_ended ON presence (online_until) WHERE online_until IS NOT NULL;
