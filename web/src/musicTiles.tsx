import { useState } from "react";
import { Button } from "@radix-ui/themes";
import { Download, Play } from "lucide-react";
import { Link } from "react-router-dom";
import { Table } from "./ui";
import { LibraryDeletion, selectionClick } from "./components/LibraryDeletion";
import {
  MusicEditButton,
  type MusicEditorTarget,
} from "./components/MusicLibraryEditor";
import {
  MusicFileCells,
  MusicFileColumnHeadings,
  MusicFilenameToggle,
} from "./musicFile";
import { useMusicPlayer, type PlayerTrack } from "./musicPlayer";
import { albumCoverURL, artistImageURL } from "./musicArtwork";
import { formatTrackDuration } from "./ui/format";
import type { MusicAlbum, MusicArtist, MusicArtistTrack } from "./api";

function statusKind(status: string, monitored: boolean) {
  if (status === "available") return "success";
  return monitored ? "danger" : "disabled";
}

export type TileSelection = { checked: boolean; toggle: () => void };

export function SelectionBox({
  selection,
  name,
}: {
  selection: TileSelection;
  name: string;
}) {
  return (
    <input
      type="checkbox"
      aria-label={`Select ${name}`}
      checked={selection.checked}
      onChange={selection.toggle}
    />
  );
}

export function RecordSleeve({
  initial,
  anchor,
}: {
  initial: string;
  anchor?: string;
}) {
  return (
    <span className="mus-tile-fallback mus-record-sleeve" aria-hidden="true">
      {anchor && <span className="mus-tile-anchor">{anchor}</span>}
      <span className="mus-record">
        <span className="mus-record-label">{initial}</span>
      </span>
    </span>
  );
}

export function artistPlayerTrack(
  track: MusicArtistTrack,
  artistName: string,
): PlayerTrack | null {
  if (!track.file_id) return null;
  return {
    fileID: track.file_id,
    title: track.title,
    artist: artistName,
    album: track.album_title,
    coverURL:
      albumCoverURL(track.album_id, track.cover_url) ||
      track.cover_url ||
      undefined,
    durationMS: track.duration_ms,
    albumID: track.album_id,
  };
}

export function ArtistTile({
  artist,
  selection,
  anchor,
  onEdit,
}: {
  artist: MusicArtist;
  selection?: TileSelection;
  anchor?: string;
  onEdit?: (target: MusicEditorTarget) => void;
}) {
  const [failed, setFailed] = useState(false);
  const initial = artist.name.trim().charAt(0).toUpperCase() || "?";
  const label =
    artist.status === "available" ? "In library" : "No registered files";
  const imageURL = artistImageURL(artist.id) || artist.image_url;
  return (
    <li
      className={selection?.checked ? "lib-card is-selected" : "lib-card"}
      data-selecting={!!selection || undefined}
      onClickCapture={selection && selectionClick(selection.toggle)}
    >
      {selection && (
        <span className="lib-card-select">
          <SelectionBox selection={selection} name={artist.name} />
        </span>
      )}
      <Link
        className="lib-card-art mus-card-art"
        to={`/music/artists/${artist.id}`}
        tabIndex={selection ? -1 : undefined}
        aria-label={`Open ${artist.name}`}
      >
        <RecordSleeve initial={initial} anchor={anchor} />
        {imageURL && !failed && (
          <img
            className="mus-tile-img"
            src={imageURL}
            alt=""
            loading="lazy"
            referrerPolicy="no-referrer"
            onError={() => setFailed(true)}
          />
        )}
      </Link>
      <span
        className={`lib-status-bar is-${statusKind(artist.status, artist.monitored)}`}
        title={label}
      />
      <div className="lib-card-info">
        <div className="lib-card-line">
          <h2 className="lib-card-title">
            <Link
              to={`/music/artists/${artist.id}`}
              tabIndex={selection ? -1 : undefined}
            >
              {artist.name}
            </Link>
          </h2>
          {!selection && onEdit && !!artist.id && (
            <MusicEditButton
              label={`Edit artist ${artist.name}`}
              onClick={() =>
                onEdit({
                  kind: "artists",
                  ids: [artist.id!],
                  label: artist.name,
                })
              }
            />
          )}
        </div>
        <div className="lib-card-meta">
          <span>
            {artist.album_count} {artist.album_count === 1 ? "album" : "albums"}
          </span>
          <span>
            {[artist.type, artist.country].filter(Boolean).join(" · ") ||
              "Artist"}
          </span>
        </div>
        {artist.disambiguation && (
          <span className="lib-profile">{artist.disambiguation}</span>
        )}
        <span className="sr-only">{label}</span>
      </div>
    </li>
  );
}

export function AlbumTile({
  album,
  onDownload,
  showArtist = false,
  selection,
  onEdit,
}: {
  album: MusicAlbum;
  onDownload?: (album: MusicAlbum) => void;
  showArtist?: boolean;
  selection?: TileSelection;
  onEdit?: (target: MusicEditorTarget) => void;
}) {
  const [failed, setFailed] = useState(false);
  const label =
    album.status === "available" ? "In library" : "No registered files";
  const type =
    [album.primary_type, ...(album.secondary_types ?? [])]
      .filter(Boolean)
      .join(" · ") || "Release";
  const coverURL = albumCoverURL(album.id) || album.cover_url;
  return (
    <li
      className={selection?.checked ? "lib-card is-selected" : "lib-card"}
      data-selecting={!!selection || undefined}
      onClickCapture={selection && selectionClick(selection.toggle)}
    >
      {selection && (
        <span className="lib-card-select">
          <SelectionBox selection={selection} name={album.title} />
        </span>
      )}
      <Link
        className="lib-card-art mus-card-art"
        to={`/music/albums/${album.id}`}
        tabIndex={selection ? -1 : undefined}
        aria-label={`Open ${album.title}`}
      >
        <RecordSleeve
          initial={album.title.trim().charAt(0).toUpperCase() || "?"}
        />
        {coverURL && !failed && (
          <img
            className="mus-tile-img"
            src={coverURL}
            alt=""
            loading="lazy"
            referrerPolicy="no-referrer"
            onError={() => setFailed(true)}
          />
        )}
      </Link>
      <span
        className={`lib-status-bar is-${statusKind(album.status, album.monitored)}`}
        title={label}
      />
      <div className="lib-card-info">
        <div className="lib-card-line">
          <h2 className="lib-card-title">
            <Link
              to={`/music/albums/${album.id}`}
              tabIndex={selection ? -1 : undefined}
            >
              {album.title}
            </Link>
          </h2>
          {!selection && onEdit && !!album.id && (
            <MusicEditButton
              label={`Edit album ${album.title}`}
              onClick={() =>
                onEdit({ kind: "albums", ids: [album.id!], label: album.title })
              }
            />
          )}
        </div>
        <div className="lib-card-meta">
          {showArtist && album.artist_name && <span>{album.artist_name}</span>}
          <span>{album.year ?? "Year unknown"}</span>
          <span>
            {album.track_count
              ? `${album.track_count} ${album.track_count === 1 ? "track" : "tracks"}`
              : "Tracks not loaded"}
          </span>
        </div>
        <span className="lib-profile">{type}</span>
        {!selection && onDownload && album.status !== "available" && (
          <Button
            size="1"
            variant="soft"
            className="mus-card-download"
            onClick={() => onDownload(album)}
          >
            <Download size={14} aria-hidden="true" />
            Download
          </Button>
        )}
        <span className="sr-only">{label}</span>
      </div>
    </li>
  );
}

export function LibraryTrackTable({
  tracks,
  select,
  onDeleted,
  onEdit,
  label = "Music tracks",
}: {
  tracks: MusicArtistTrack[];
  select?: (id: number) => TileSelection;
  onDeleted?: () => void;
  onEdit?: (target: MusicEditorTarget) => void;
  label?: string;
}) {
  const player = useMusicPlayer();
  const [showFilenames, setShowFilenames] = useState(false);
  const playable = tracks
    .map((track) => artistPlayerTrack(track, track.artist_name ?? ""))
    .filter((track): track is PlayerTrack => track !== null);
  return (
    <>
      <MusicFilenameToggle
        checked={showFilenames}
        onChange={setShowFilenames}
      />
      <Table label={label}>
        <thead>
          <tr>
            {select && (
              <th scope="col">
                <span className="sr-only">Select</span>
              </th>
            )}
            <th scope="col" className="is-shrink">
              #
            </th>
            <th scope="col">Title</th>
            <th scope="col">Artist</th>
            <th scope="col">Album</th>
            <th scope="col">Duration</th>
            <MusicFileColumnHeadings showFilename={showFilenames} />
            <th scope="col" className="is-actions">
              <span className="sr-only">Play</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {tracks.map((track) => {
            const fileID = track.file_id;
            const selection = select && track.id ? select(track.id) : undefined;
            return (
              <tr
                data-selecting={!!selection || undefined}
                className={selection?.checked ? "is-selected" : undefined}
                onClickCapture={selection && selectionClick(selection.toggle)}
                key={
                  track.id ??
                  `${track.album_id}-${track.disc}-${track.number}-${track.title}`
                }
              >
                {select && (
                  <td>
                    {selection && (
                      <SelectionBox selection={selection} name={track.title} />
                    )}
                  </td>
                )}
                <td>
                  {track.disc > 1
                    ? `${track.disc}.${track.number}`
                    : track.number}
                </td>
                <td>{track.title}</td>
                <td>{track.artist_name || ""}</td>
                <td>
                  <Link
                    to={`/music/albums/${track.album_id}`}
                    tabIndex={select ? -1 : undefined}
                  >
                    {track.album_title}
                  </Link>
                </td>
                <td>{formatTrackDuration(track.duration_ms)}</td>
                <MusicFileCells track={track} showFilename={showFilenames} />
                <td className="is-actions">
                  {!select && onEdit && !!track.id && (
                    <MusicEditButton
                      label={`Edit track ${track.title}`}
                      onClick={() =>
                        onEdit({
                          kind: "tracks",
                          ids: [track.id!],
                          label: track.title,
                        })
                      }
                    />
                  )}
                  {fileID && !select ? (
                    <Button
                      size="1"
                      variant="ghost"
                      color="gray"
                      aria-label={`Play ${track.title}`}
                      onClick={() => {
                        const item = artistPlayerTrack(
                          track,
                          track.artist_name ?? "",
                        );
                        if (item) player.play(item, playable);
                      }}
                    >
                      <Play size={14} aria-hidden="true" />
                    </Button>
                  ) : null}
                  {!select && onDeleted && track.id && (
                    <LibraryDeletion
                      selection="tracks"
                      ids={[track.id]}
                      label="Delete track"
                      name={track.title}
                      onDone={onDeleted}
                    />
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </Table>
    </>
  );
}
