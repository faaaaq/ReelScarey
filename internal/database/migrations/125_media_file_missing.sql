-- Registered media files can be removed or moved outside ReelScarey. A bounded,
-- stat-only worker rechecks each registered path and records what it found.
-- checked_at=0 means the file was never checked and is treated as present.
-- missing_at NULL means the file existed at its last check (or was never
-- checked); a value is the unixepoch when the file was absent at its registered
-- path. Restoring the file clears missing_at and refreshes checked_at.
ALTER TABLE media_files ADD COLUMN checked_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE media_files ADD COLUMN missing_at INTEGER;
