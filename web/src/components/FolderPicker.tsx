import { useEffect, useState } from "react";
import { Button, TextField } from "@radix-ui/themes";
import { ChevronUp, Folder, FolderOpen, FolderSearch } from "lucide-react";
import { api, messageFor } from "../api";
import { Alert, Modal } from "../ui";

export type BrowseEntry = { name: string; path: string };

export type BrowseListing = {
  key: string;
  root: string;
  dir: string;
  parent: string;
  entries: BrowseEntry[];
  truncated: boolean;
};

/** The folder one level above a relative path, or "" at the browsable root. */
function browseParent(dir: string) {
  const index = dir.lastIndexOf("/");
  return index < 0 ? "" : dir.slice(0, index);
}

/**
 * Picks one folder by browsing a root the server can enumerate, so a path never
 * has to be typed by hand. Only folders are listed, and only folders the server
 * would accept for that setting.
 */
export function FolderPicker({
  open,
  onOpenChange,
  libraryKey,
  root = "media",
  title = "Choose a folder",
  initialDir,
  mustNotExist = false,
  onPick,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  libraryKey: string;
  root?: "media" | "downloads";
  title?: string;
  initialDir: string;
  mustNotExist?: boolean;
  onPick: (path: string) => void;
}) {
  const [dir, setDir] = useState(initialDir);
  const [newName, setNewName] = useState("");
  const [listing, setListing] = useState<BrowseListing>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const rootLabel = root === "downloads" ? "Downloads root" : "Media root";

  useEffect(() => {
    if (open) {
      setDir(initialDir);
      setNewName("");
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
      `/library/roots/browse?key=${encodeURIComponent(libraryKey)}&root=${encodeURIComponent(root)}&dir=${encodeURIComponent(dir)}`,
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
  }, [open, libraryKey, root, dir]);

  const crumbs = dir ? dir.split("/") : [];
  const name = newName.trim();
  // A listing that loaded proves the folder exists; a missing folder answers
  // with an error instead. Comparing entries would never match, because a
  // listing holds the children of the selected folder, not its siblings. A
  // typed name makes the target a new folder, so the warning no longer applies.
  const taken = mustNotExist && dir !== "" && !!listing && !error && !name;
  const target = name ? (dir ? `${dir}/${name}` : name) : dir;
  const blocked = busy || !!error || taken || (mustNotExist && !name);

  return (
    <Modal
      open={open}
      onOpenChange={onOpenChange}
      title={title}
      description={`Browse below the ${rootLabel.toLowerCase()} and pick a folder. Only folders are listed.`}
      size="medium"
      footer={
        <>
          <Button variant="soft" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button
            onClick={() => {
              onPick(target);
              onOpenChange(false);
            }}
            disabled={blocked}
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
          {rootLabel}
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
      {busy && <p className="adm-hint">Loading folders...</p>}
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
        Selected:{" "}
        <code className="adm-path">
          {target || `(${rootLabel.toLowerCase()})`}
        </code>
      </p>
      {mustNotExist && (
        <div className="rs-row">
          <TextField.Root
            aria-label="New folder name"
            placeholder="New folder name"
            value={newName}
            onChange={(event) => setNewName(event.target.value)}
          />
        </div>
      )}
      {taken && (
        <Alert kind="warning">
          That folder already exists. Type a new folder name to create one.
        </Alert>
      )}
    </Modal>
  );
}

/**
 * A folder text field with a Browse button that opens the picker. The field
 * stays editable so a path can still be pasted.
 */
export function FolderField({
  value,
  onChange,
  ariaLabel,
  libraryKey,
  title,
  root = "media",
  disabled = false,
  mustNotExist = false,
}: {
  value: string;
  onChange: (path: string) => void;
  ariaLabel: string;
  libraryKey: string;
  title?: string;
  root?: "media" | "downloads";
  disabled?: boolean;
  mustNotExist?: boolean;
}) {
  const [open, setOpen] = useState(false);
  return (
    <div className="rs-row">
      <TextField.Root
        aria-label={ariaLabel}
        value={value}
        disabled={disabled}
        onChange={(event) => onChange(event.target.value)}
      />
      <Button
        variant="soft"
        aria-label={`Browse for ${ariaLabel.toLowerCase()}`}
        disabled={disabled}
        onClick={() => setOpen(true)}
      >
        <FolderSearch size={16} aria-hidden="true" />
        Browse
      </Button>
      <FolderPicker
        open={open}
        onOpenChange={setOpen}
        libraryKey={libraryKey}
        root={root}
        title={title ?? `Choose ${ariaLabel.toLowerCase()}`}
        initialDir={value}
        mustNotExist={mustNotExist}
        onPick={onChange}
      />
    </div>
  );
}
