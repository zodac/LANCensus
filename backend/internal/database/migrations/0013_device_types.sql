-- Categories are called device types, also in the interface, the API and the settings
ALTER TABLE category RENAME TO device_type;
ALTER TABLE device RENAME COLUMN category_id TO device_type_id;
