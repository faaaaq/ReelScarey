-- Durable review state for the music import flow. The ambiguity flag used to
-- live only in memory, so a restart lost the reason a file stayed unresolved
-- and the weaker local fallback could resolve it into a guessed identity.
ALTER TABLE music_scan_files ADD COLUMN ambiguous INTEGER NOT NULL DEFAULT 0;

-- User-maintained artist aliases. They extend the reviewed alias groups in
-- code so a local spelling can be matched to the catalog name without a
-- provider round trip.
CREATE TABLE music_artist_aliases (
    id INTEGER PRIMARY KEY,
    alias TEXT NOT NULL,
    canonical TEXT NOT NULL,
    source TEXT NOT NULL DEFAULT 'user' CHECK(source IN ('user','musicbrainz')),
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE UNIQUE INDEX music_artist_aliases_pair ON music_artist_aliases(alias, canonical);
CREATE INDEX music_artist_aliases_alias ON music_artist_aliases(alias);
