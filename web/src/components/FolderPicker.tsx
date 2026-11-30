import { useEffect, useState } from "react";
import { Button } from "@radix-ui/themes";
import { ChevronUp, Folder, FolderOpen } from "lucide-react";
import { api, messageFor } from "../api";
import { Alert, Modal } from "../ui";

export type BrowseEntry = { name: string; path: string };

export type BrowseListing = {
  key: string;
  dir: string;
  parent: string;
  entries: BrowseEntry[];
  truncated: boolean;
};

/** The folder one level above a relative path, or "" at the media root. */
function browseParent(dir: string) {
  const index = dir.lastIndexOf("/");
  return index < 0 ? "" : dir.slice(0, index);
}

/**
 * Picks one folder below the media root by browsing it, so a scan folder never
 * has to be typed by hand. Only folders the server would accept as a scan root
 * are listed.
 */
export function FolderPicker({
  open,
  onOpenChange,
  libraryKey,
  initialDir,
  onPick,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  libraryKey: string;
  initialDir: string;
  onPick: (path: string) => void;
}) {
  const [dir, setDir] = useState(initialDir);
  const [listing, setListing] = useState<BrowseListing>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (open) {
      setDir(initialDir);
      setListing(undefined);
      setError("");
    }
  }, [open, initialDir]);

  useEffect(() => {
    if (!open) return;
    let live = true;
    setBusy(true);
    setError("");
    api<BrowseListing>(
      `/library/roots/browse?key=${encodeURIComponent(libraryKey)}&dir=${encodeURIComponent(dir)}`,
    )
      .then((next) => {
        if (live) setListing(next);
      })
      .catch((e) => {
        if (live) setError(messageFor(e));
      })
      .finally(() => {
        if (live) setBusy(false);
      });
    return () => {
      live = false;
    };
  }, [open, libraryKey, dir]);

  const crumbs = dir ? dir.split("/") : [];

  return (
    <Modal
      open={open}
      onOpenChange={onOpenChange}
      title="Choose a scan folder"
      description="Browse below the media root and pick the folder to scan. Only folders are listed."
      size="medium"
      footer={
        <>
          <Button variant="soft" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button
            onClick={() => {
              onPick(dir);
              onOpenChange(false);
            }}
            disabled={busy || !!error}
          >
            <FolderOpen size={16} aria-hidden="true" />
            Use this folder
          </Button>
        </>
      }
    >
      <nav className="rs-row rs-browse-crumbs" aria-label="Folder path">
        <Button
          variant="ghost"
          size="1"
          onClick={() => setDir("")}
          disabled={busy || dir === ""}
        >
          Media root
        </Button>
        {crumbs.map((name, index) => (
          <Button
            key={`${name}-${index}`}
            variant="ghost"
            size="1"
            onClick={() => setDir(crumbs.slice(0, index + 1).join("/"))}
            disabled={busy || index === crumbs.length - 1}
          >
            {name}
          </Button>
        ))}
      </nav>
      {error && <Alert kind="danger">{error}</Alert>}
      {busy && <p className="adm-hint">Loading folders…</p>}
      {!busy && (
        <div className="rs-browse-list" role="listbox" aria-label="Folders">
          {dir !== "" && (
            <div className="rs-browse-row">
              <button
                type="button"
                className="rs-link-button"
                onClick={() => setDir(listing?.parent ?? browseParent(dir))}
              >
                <ChevronUp size={16} aria-hidden="true" />
                Up one level
              </button>
            </div>
          )}
          {(listing?.entries ?? []).map((entry) => (
            <div key={entry.path} className="rs-browse-row">
              <button
                type="button"
                role="option"
                aria-selected={false}
                className="rs-link-button"
                onClick={() => setDir(entry.path)}
              >
                <Folder size={16} aria-hidden="true" />
                {entry.name}/
              </button>
            </div>
          ))}
          {listing && listing.entries.length === 0 && !error && (
            <p className="adm-hint">No sub-folders here. Use this folder.</p>
          )}
          {listing?.truncated && (
            <p className="adm-hint">
              This folder holds more sub-folders than can be listed. Type the
              path instead.
            </p>
          )}
        </div>
      )}
      <p className="adm-hint">
        Selected: <code className="adm-path">{dir || "(media root)"}</code>
      </p>
    </Modal>
  );
}
