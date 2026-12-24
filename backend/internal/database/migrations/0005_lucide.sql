-- The icons are Lucide's now, and it has other names for some
UPDATE category SET icon = CASE icon
    WHEN 'desktop' THEN 'monitor'
    WHEN 'device' THEN 'cpu'
    WHEN 'game' THEN 'gamepad-2'
    WHEN 'home' THEN 'house'
    WHEN 'light' THEN 'lightbulb'
    WHEN 'phone' THEN 'smartphone'
    WHEN 'storage' THEN 'hard-drive'
    ELSE icon
END;
