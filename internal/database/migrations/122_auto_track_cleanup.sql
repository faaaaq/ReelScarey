-- Automatic track cleanup after a download is imported.
--
-- 'off' keeps today's behaviour: the owner has to review and queue a track
-- cleanup. 'subtitles', 'audio' and 'both' queue one durable track-cleanup
-- plan for each newly registered file using the same language-profile policy
-- the manual cleanup reviews, so a fresh import already hides (or removes)
-- unwanted subtitle and audio tracks instead of waiting for a manual pass.
ALTER TABLE subtitle_preferences ADD COLUMN auto_cleanup TEXT NOT NULL DEFAULT 'off' CHECK(auto_cleanup IN ('off','subtitles','audio','both'));
