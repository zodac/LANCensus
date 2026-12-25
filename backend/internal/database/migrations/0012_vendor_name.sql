-- What to show instead of the vendors of the device's MACs, which each scan looks up again. Empty: show those
ALTER TABLE device ADD COLUMN vendor_name text NOT NULL DEFAULT '';
