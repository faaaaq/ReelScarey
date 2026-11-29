-- Filesystem work remains serialized by the organization worker. Allow durable
-- queued jobs behind a track cleanup so unrelated reviewed deletions can run
-- between cleanup files instead of waiting for the whole batch.
DROP INDEX IF EXISTS organization_one_work;
