# Library management controls

| Request | Location and behavior |
| --- | --- |
| Delete multiple movies, shows, or anime | Enable **Select**, choose entries, then **Delete selected** in the selection bar. |
| Delete multiple music entries | Music's Artists, Albums, and Tracks views each support **Select** and **Delete selected**. |
| Select by clicking anywhere | In selection mode, titles, artwork, metadata, and row/card backgrounds toggle selection. Normal detail navigation resumes after leaving selection mode. |
| Delete a whole movie or series | **Delete movie** or **Delete series** in the detail-page toolbar. |
| Delete individual video files | **Delete file** beside each registered file under **Files & History**. Series episode rows also expose their attached file's delete action. Shared episode files remove every reference to that file. |
| Delete a whole season | Expand the season on the series page and use **Delete season** beside the episode tools. It removes every registered file of the loaded episodes after the same reviewed deletion; unloaded seasons have nothing to delete. |
| Delete music artists, albums, tracks, or files | Artist and album toolbars delete the entire saved entry. Track tables offer **Delete track**; the album's registered-file table offers **Delete file** for individual copies. |
| Delete subtitles in batches | Settings → Subtitles → **Subtitle tracks**. Choose all subtitles, subtitles outside configured languages, or non-forced subtitles outside configured languages. Choose all video libraries or one library. Both embedded and external subtitles are included. |
| Clean up audio tracks | Settings → Subtitles → **Audio tracks**. Keep the original language, configured languages, and tracks with unknown language tags. Items without a known original language or a safe remaining audio track are skipped and reported. |
| Clean tracks for one movie/show | Open the title's detail page and choose **Open track cleanup**. **Tracks** offers subtitles and audio outside the configured languages in one review, plus the individual subtitle-only and audio-only choices. Review the selection, then choose **Hide in place** (the non-destructive default on Matroska) or **Remove tracks** where supported. |
| Clean tracks automatically after every download | Settings → Subtitles → **Automatic track cleanup after an import**. Choose subtitles, audio, or both. Each completed download import registers its file and then queues the same reviewed cleanup plan for that file, so no manual pass is needed. Off is the default, and a busy library only delays the plan; it never fails the import. || Correct titles after matching/import | Durable workers inspect registered videos and matched music. Video titles follow the matched movie or episode; a multi-episode file uses its show and episode range. Music tags follow the matched track, album, and artist. Older registrations are also queued on upgrade. Already-correct tags need no rewrite. Failed music writes stay queued for retry. |
| Reject releases per library | Releases → **Release blacklist** → **Library release rules**. Choose a library, type a word or phrase such as `cam` or `german dl`, and add it. Any release whose title contains it as whole words is ineligible for that library's scheduled searches, feed checks and announces, and the recorded decision names the phrase. A title follows its effective library (assignment, else the anime/movie/TV default). Manual release picks stay your explicit choice. |
| Remove redundant Automation links | Movie and show detail toolbars no longer link to the Automation page. Search actions remain available there. || Artist albums and singles | Artist pages initially show albums with registered files. **Show all albums** opens the rest of the discography. Single releases are grouped in one expandable **Singles** item. |
| Stopped downloads | **Tracking stopped** entries are excluded from Activity Queue and retained in **History**. |

Deletion first presents a review. By default registered files and recognized
subtitle companions are permanently deleted after confirmation. **Keep files on
disk** removes the catalog registrations while retaining the files.
Download-client sources remain intact. Permanent deletion cannot be undone.

Embedded metadata and track changes use a verified container rewrite that keeps
the retained media packets. Selected external subtitles are permanently deleted. Cleanup
does not require a subtitle-provider account or a successful provider settings
request. Save Languages & tracks changes before reviewing cleanup.

Permanent deletion reviews use file identity, size, modification time, and bounded
content observations instead of reading entire movies. A busy media worker is
reported immediately. The confirmed plan records outstanding file deletions so
an interrupted job can resume; replaced or changed files are refused. Existing
plans explicitly reviewed as retained-trash moves keep their original behavior.

Metadata checks run in the background and can take time for a large existing
collection. Pending organization or recovery work delays these workers. No
operation tests or changes an owner's media during development validation.
