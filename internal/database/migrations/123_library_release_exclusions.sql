-- Owner-defined release exclusions, scoped to one organization library.
--
-- Each row is one word or phrase. A release whose title contains the phrase as
-- whole words is ineligible for automatic grabs of titles in that library, with
-- the rejection recorded like any other quality decision. The normalized form is
-- stored so uniqueness and matching ignore case, punctuation and spacing.
CREATE TABLE library_release_exclusions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    library_key TEXT NOT NULL,
    pattern TEXT NOT NULL,
    normalized TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    UNIQUE (library_key, normalized)
);
CREATE INDEX library_release_exclusions_lookup ON library_release_exclusions(library_key, normalized);
