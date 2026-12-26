-- dns_name: what to show instead of the DNS names that the scans find for the device's MACs, as with vendor_name. Empty: show those
ALTER TABLE device ADD COLUMN dns_name text NOT NULL DEFAULT '';
