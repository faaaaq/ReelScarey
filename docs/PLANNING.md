# Wanted and release calendar (0.12 development)

Wanted and Calendar are read-only views of the saved catalog. They work without
an indexer, download client or live TMDb connection. Opening or refreshing these
pages does not scan disks, refresh metadata, change monitoring, queue searches or
submit downloads. Existing automation settings continue independently.

## Wanted

Open Wanted from navigation or the dashboard. It defaults to effectively monitored,
released missing items. Movies are single entries; TV entries are loaded episodes,
not whole shows or invented season placeholders. A show, its season and its episode
must all be monitored to appear with Monitored only. Include paused shows their
saved selections and explains which monitoring level pauses them.

Choose a media type, status, monitoring scope or literal title/episode search.
Filter changes reset pagination; URLs retain filters for bookmarks and browser
back/forward. Counts follow title, kind and monitoring filters, independently of
the currently selected status. Each page returns up to 50 entries.

Statuses have this precedence:

1. **In library:** a file registration whose registered path was present at the
   last background check, including shared episode files. A registration the
   reconciler marked missing is not on disk, so it no longer counts as in
   library. These entries appear in Calendar; Wanted excludes them.
2. **Needs attention:** a tracked blocked/failed download reserves this target.
3. **In progress:** another active queued/submitting/downloading/importing job.
4. **No date:** no valid full calendar date in saved metadata.
5. **Upcoming:** the saved date is later than the current day in the server's
   configured timezone.
6. **Missing:** a saved date is today or earlier, without a registration/active job.

Completed/cancelled jobs do not keep a target in progress. Stopped tracking with
no file registration makes the target missing/upcoming/undated again. Available
episode associations count once per episode even when a video covers several.
Availability is a catalog fact, not a fresh filesystem-health check. Missing is
not a promise that a release exists or satisfies an automation profile. Status
labels are informational: automatic movie searches include every monitored
missing movie, including one still labeled Upcoming.

Find releases opens the existing movie or individual-episode search for explicit
review. View activity opens the actual tracked job. View movie/show opens saved
details. These links do not automatically search providers or submit downloads.
Manual release searches can be used for paused/undated/upcoming targets;
automatic searches still require monitoring, policies and a connected source,
and TV episodes still need a valid aired date.

## Calendar

Calendar is a chronological monthly agenda of saved movie release dates and loaded
episode air dates, including registered items. Previous/next month, the month
picker and Current month retain other filters. Months are validated as YYYY-MM,
years 0001–9999, and default to the server's current month in its configured
timezone (`TZ`; UTC when unset). The month grid is one unpaginated view: it
requests `grid=1`, so the server returns the complete Sunday-first weeks the grid
renders (including adjacent-month leading/trailing days), forces page 1 and
bounds the read at 1000 items. If a single grid span is busier than that, the
items are truncated and the page says so instead of paging silently. Agenda/list
views keep the ordinary 50-item paging. Dates are civil dates displayed without
shifting the date to the browser's time zone.

A movie has one canonical `release_date` plus optional theatrical, digital and
physical dates saved from TMDb release metadata. Calendar lists one row per known
kind in the requested month (`release_kind` `theatrical`, `digital` or `physical`)
and uses that kind's date. When no detailed kind has a valid date, it keeps one
row with an empty `release_kind` from the canonical date, matching earlier
behavior. Rows also carry the saved `theatrical_date`, `digital_date` and
`physical_date` so an entry can show every known date; missing values are empty.
Wanted remains one row per movie using the canonical date. A calendar-only
Releases filter (`release=all|theatrical|digital|physical`, default all) narrows
the agenda; it is rejected on Wanted. Detailed dates come from TMDb only when
movie metadata is refreshed through the normal screen, so existing titles can
remain canonical-only until refreshed.

Episode dates do not include broadcast times or establish download availability.
Only cached metadata is used; refresh movie/show/season metadata through its normal
screen when needed. Unloaded-season coverage and untracked missing items with no
valid date are called out. The latter link opens the same scope in Wanted.
Episodes not yet saved cannot be forecast. Partially known seasons and future
metadata changes can also make the agenda incomplete.

Dates must have ten-character YYYY-MM-DD form, years 0001–9999, and normalize to
the same day in SQLite. Impossible dates such as February 30, timestamps and
unknown values are undated. Scheduled searches use this same date validity rule;
invalid dates cannot authorize provider work. Comparing today uses the server's
configured timezone consistently
with automation. There is no scheduling or monitoring mutation in these pages.

## API and limits

GET `/api/v1/wanted` and `/api/v1/calendar` require the administrator session.
Supported parameters: kind (all/movie/series), status, monitored (monitored/all),
query (up to 200 UTF-8 bytes, no controls), page (1–100000), plus month for
Calendar and its calendar-only release filter (all/theatrical/digital/physical,
default all) and `grid` (`1` for the month grid's visible weeks). Supplying
release or grid to Wanted is rejected. Unknown or repeated
parameters and invalid filters return 400. SQL parameters escape LIKE wildcards,
so `%`, `_` and backslash searches are literal; SQLite's built-in
case-insensitive matching applies to ASCII letters.

Responses include items, filtered status counts, coverage, total/page/limit (50,
or 1000 for a grid=1 calendar request),
as_of_date, month and effective filters. Items contain catalog IDs, normalized date,
release kind and the three saved movie dates, monitoring explanation, registration
status and non-secret tracked job ID/state/protocol. Credentials, client addresses,
metainfo, NZBs and filesystem paths are not exposed. Reads use a transaction for a
coherent response and a five-second request budget. Sorting is date (undated last),
release kind, title ignoring ASCII case, parent ID and episode ID. New requests
reflect catalog changes; bookmarks are filters, not frozen snapshots.

Migration 057 adds the three movie date columns with empty defaults; existing
rows and the canonical release_date are preserved. This milestone did not add
changed/deleted-file checks, future episode prediction, timezone-specific
broadcasts, upgrade replacement, bulk actions, media requests or private-account
acceptance. Later releases add a durable automatic metadata queue for added,
registered and imported titles plus library-wide refresh.
