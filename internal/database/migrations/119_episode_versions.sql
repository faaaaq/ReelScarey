-- An episode can have several reviewed file versions. Keep the episode/file
-- pair unique without preventing a second, distinct file from being linked.
PRAGMA defer_foreign_keys=ON;
DROP TRIGGER IF EXISTS video_title_episode_refreshed;
DROP TRIGGER IF EXISTS video_title_episode_linked;
CREATE TABLE episode_files_next (
 episode_id INTEGER NOT NULL REFERENCES episodes(id),
 media_file_id INTEGER NOT NULL REFERENCES media_files(id),
 PRIMARY KEY(episode_id,media_file_id)
);
INSERT INTO episode_files_next(episode_id,media_file_id)
 SELECT episode_id,media_file_id FROM episode_files;
DROP TABLE episode_files;
ALTER TABLE episode_files_next RENAME TO episode_files;
CREATE INDEX episode_media_file ON episode_files(media_file_id);
CREATE INDEX episode_file_version ON episode_files(episode_id,media_file_id);
CREATE TRIGGER video_title_episode_linked AFTER INSERT ON episode_files BEGIN
 INSERT INTO video_title_updates(media_file_id) VALUES(NEW.media_file_id) ON CONFLICT(media_file_id) DO UPDATE SET next_attempt=0;
END;
CREATE TRIGGER video_title_episode_refreshed AFTER UPDATE OF title ON episodes WHEN OLD.title<>NEW.title BEGIN
 INSERT INTO video_title_updates(media_file_id) SELECT media_file_id FROM episode_files WHERE episode_id=NEW.id
 ON CONFLICT(media_file_id) DO UPDATE SET next_attempt=0;
END;

-- Only the explicit duplicate-resolution workflow may set allow_versions.
-- Ordinary downloads, automatic matching and re-attachment still fail closed
-- when an episode already has a file or an active reservation.
ALTER TABLE library_scan_files ADD COLUMN allow_versions INTEGER NOT NULL DEFAULT 0 CHECK(allow_versions IN (0,1));

-- A reviewed duplicate deletion is journaled before any filesystem change.
-- pending 1 means the original still needs to be staged; pending 2 means the
-- staged copy can be removed; pending 3 means cancellation must restore it.
-- The worker also recognizes a crash between either rename and its journal
-- update. Deletion is gated on successful registration of deletion_keep_id.
ALTER TABLE library_scan_files ADD COLUMN deletion_pending INTEGER NOT NULL DEFAULT 0 CHECK(deletion_pending IN (0,1,2,3));
ALTER TABLE library_scan_files ADD COLUMN deletion_stage TEXT NOT NULL DEFAULT '';
ALTER TABLE library_scan_files ADD COLUMN deletion_keep_id TEXT NOT NULL DEFAULT '';
ALTER TABLE library_scan_files ADD COLUMN deletion_episode_id INTEGER NOT NULL DEFAULT 0;
CREATE INDEX library_duplicate_deletion ON library_scan_files(deletion_pending,lease_until) WHERE deletion_pending<>0;
PRAGMA defer_foreign_keys=OFF;
