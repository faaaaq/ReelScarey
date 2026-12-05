-- Automatic embedded-title updates retry a failed attempt after five minutes.
-- This counter bounds that loop: the worker journals each failure and gives up
-- (dropping the queue row) after three attempts instead of retrying the same
-- unreadable file forever. Existing rows start at zero so they keep the full
-- budget.
ALTER TABLE video_title_updates ADD COLUMN attempts INTEGER NOT NULL DEFAULT 0;
