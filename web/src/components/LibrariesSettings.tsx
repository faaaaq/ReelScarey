import { useId, useState } from "react";
import { Link } from "react-router-dom";
import { Button, TextField } from "@radix-ui/themes";
import { FolderInput, FolderSearch, Plus, Save, Trash2 } from "lucide-react";
import { api, messageFor } from "../api";
import { FolderPicker } from "./FolderPicker";
import {
  Alert,
  ConfirmDialog,
  FieldSet,
  FormGroup,
  Modal,
  PageToolbar,
  ToolbarButton,
  ToolbarSection,
} from "../ui";

export type LibraryScanRoot = {
  path: string;
  available: boolean;
  default: boolean;
  message?: string;
};

export type LibraryEntry = {
  key: string;
  name: string;
  folder: string;
  content: "movie" | "series" | "mixed" | string;
  preset: "legacy" | "emby" | "jellyfin" | "plex" | "custom" | string;
  movie_template: string;
  series_template: string;
  episode_template: string;
  path?: string;
  builtin?: boolean;
  titles?: number;
  scan_roots?: LibraryScanRoot[];
  scan_roots_configured?: boolean;
};

export type LibrariesConfig = {
  revision: number;
  main_root: string;
  libraries: LibraryEntry[];
};

const contentLabels: Record<string, string> = {
  movie: "Movies",
  series: "TV shows",
  mixed: "Movies and TV shows",
};

const presetLabels: Record<string, string> = {
  legacy: "Plain names (no id tag)",
  emby: "Emby [tmdbid=…]",
  jellyfin: "Jellyfin [tmdbid-…]",
  plex: "Plex {{tmdb-…}}",
  custom: "Custom templates",
};

function resolvedPath(root: string, folder: string) {
  const base = root.replace(/\/+$/, "");
  return `${base}/${folder.replace(/^\/+/, "")}`;
}

export function LibrariesSettings({
  config,
  saved,
}: {
  config: LibrariesConfig;
  saved: () => void;
}) {
  const [libraries, setLibraries] = useState<LibraryEntry[]>(config.libraries);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [relocating, setRelocating] = useState<LibraryEntry | null>(null);
  const [relocateTo, setRelocateTo] = useState("");
  const [relocateError, setRelocateError] = useState("");
  const [reviewID, setReviewID] = useState("");
  const [dirty, setDirty] = useState(false);
  const [pickingRelocate, setPickingRelocate] = useState(false);

  function change(next: LibraryEntry[]) {
    setLibraries(next);
    setDirty(true);
    setNotice("");
  }

  function update(index: number, patch: Partial<LibraryEntry>) {
    change(
      libraries.map((library, n) =>
        n === index ? { ...library, ...patch } : library,
      ),
    );
  }

  function addLibrary() {
    const used = new Set(libraries.map((library) => library.key));
    let n = libraries.length + 1;
    while (used.has(`library-${n}`)) n += 1;
    change([
      ...libraries,
      {
        key: `library-${n}`,
        name: `Library ${n}`,
        folder: `Library ${n}`,
        content: "mixed",
        preset: "legacy",
        movie_template: "",
        series_template: "",
        episode_template: "",
        scan_roots: [],
      },
    ]);
  }

  async function save() {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await api<LibrariesConfig>("/organization", {
        method: "PUT",
        body: JSON.stringify({
          revision: config.revision,
          libraries: libraries.map((library) => ({
            key: library.key,
            name: library.name,
            folder: library.folder,
            content: library.content,
            preset: library.preset,
            movie_template: library.movie_template,
            series_template: library.series_template,
            episode_template: library.episode_template,
            scan_roots: (library.scan_roots ?? []).map((root) => ({
              path: root.path,
            })),
          })),
        }),
      });
      setDirty(false);
      setNotice("Libraries saved.");
      saved();
    } catch (e) {
      setError(messageFor(e));
    } finally {
      setBusy(false);
    }
  }

  async function relocate() {
    if (!relocating) return;
    setBusy(true);
    setRelocateError("");
    try {
      const plan = await api<{ id: string }>(
        `/organization/libraries/${encodeURIComponent(relocating.key)}/relocate`,
        {
          method: "POST",
          body: JSON.stringify({ folder: relocateTo }),
          signal: AbortSignal.timeout(120000),
        },
      );
      setReviewID(plan.id);
    } catch (e) {
      setRelocateError(messageFor(e));
    } finally {
      setBusy(false);
    }
  }

  function closeRelocate() {
    if (busy) return;
    setRelocating(null);
    setRelocateTo("");
    setRelocateError("");
    setReviewID("");
  }

  return (
    <>
      <FieldSet
        legend="Libraries"
        description="Each library is one folder below the media root. New files are written into its folder; scan folders are only read to discover files that already exist. Nothing is moved until you review and apply the change."
      >
        <FormGroup
          label="Media root"
          help="Set by the container mount and shared by every library. Library folders are relative to it."
        >
          <code className="adm-path">{config.main_root}</code>
        </FormGroup>
        {error && <Alert kind="danger">{error}</Alert>}
        {notice && <Alert kind="success">{notice}</Alert>}
        <div className="rs-stack">
          {libraries.map((library, index) => (
            <LibraryCard
              key={library.key}
              library={library}
              root={config.main_root}
              onChange={(patch) => update(index, patch)}
              onRelocate={() => {
                setRelocating(library);
                setRelocateTo(library.folder);
              }}
              onRemove={() => change(libraries.filter((_, n) => n !== index))}
            />
          ))}
        </div>
        <PageToolbar>
          <ToolbarSection>
            <ToolbarButton
              icon={Plus}
              label="Add library"
              onClick={addLibrary}
              disabled={busy}
            />
          </ToolbarSection>
          <ToolbarSection>
            <ToolbarButton
              icon={Save}
              label={busy ? "Saving…" : "Save libraries"}
              onClick={save}
              disabled={busy || !dirty}
            />
          </ToolbarSection>
        </PageToolbar>
      </FieldSet>
      <Modal
        open={!!relocating}
        onOpenChange={(open) => {
          if (!open) closeRelocate();
        }}
        title={`Relocate ${relocating?.name ?? "library"}`}
        description="The library folder is renamed and every registered path below it is rewritten. You review the move before anything changes."
        footer={
          reviewID ? (
            <Link to={`/organization?plan=${encodeURIComponent(reviewID)}`}>
              Review and apply the move
            </Link>
          ) : (
            <>
              <Button variant="soft" onClick={closeRelocate} disabled={busy}>
                Cancel
              </Button>
              <Button onClick={relocate} disabled={busy}>
                <FolderInput size={16} aria-hidden="true" />
                {busy ? "Reviewing…" : "Review move"}
              </Button>
            </>
          )
        }
      >
        <FormGroup
          label="New folder"
          htmlFor="relocate-folder"
          help="A relative folder below the media root. It must not exist yet and must not overlap another library."
        >
          <div className="rs-row">
            <TextField.Root
              id="relocate-folder"
              value={relocateTo}
              onChange={(e) => setRelocateTo(e.target.value)}
            />
            <Button
              variant="soft"
              aria-label="Browse for the new folder"
              onClick={() => setPickingRelocate(true)}
            >
              <FolderSearch size={16} aria-hidden="true" />
              Browse
            </Button>
          </div>
        </FormGroup>
        <p className="adm-hint">
          {relocating
            ? `${resolvedPath(config.main_root, relocating.folder)} → ${resolvedPath(config.main_root, relocateTo)}`
            : ""}
        </p>
        {relocateError && <Alert kind="danger">{relocateError}</Alert>}
        <FolderPicker
          open={pickingRelocate}
          onOpenChange={setPickingRelocate}
          libraryKey={relocating?.key ?? ""}
          title="Choose the new library folder"
          initialDir={relocateTo}
          mustNotExist
          onPick={setRelocateTo}
        />
      </Modal>
    </>
  );
}

function LibraryCard({
  library,
  root,
  onChange,
  onRelocate,
  onRemove,
}: {
  library: LibraryEntry;
  root: string;
  onChange: (patch: Partial<LibraryEntry>) => void;
  onRelocate: () => void;
  onRemove: () => void;
}) {
  const folderID = useId();
  const roots = library.scan_roots ?? [];
  const [picking, setPicking] = useState<number | null>(null);
  const [pickingFolder, setPickingFolder] = useState(false);
  return (
    <section className="adm-card" aria-label={library.name}>
      <header className="adm-card-head">
        <div>
          <h3>{library.name}</h3>
          <p className="adm-hint">
            {library.builtin ? "Built-in library" : "Custom library"}
            {typeof library.titles === "number"
              ? ` · ${library.titles.toLocaleString()} titles`
              : ""}
          </p>
        </div>
        <div className="rs-row">
          <Button variant="soft" onClick={onRelocate}>
            <FolderInput size={16} aria-hidden="true" />
            Relocate
          </Button>
          {!library.builtin && (
            <ConfirmDialog
              trigger={
                <Button variant="soft" color="red">
                  <Trash2 size={16} aria-hidden="true" />
                  Remove
                </Button>
              }
              title={`Remove ${library.name}?`}
              description="The library is removed from the saved list. Files on disk stay where they are, and a library that still has assigned titles cannot be removed."
              confirmLabel="Remove library"
              onConfirm={onRemove}
            />
          )}
        </div>
      </header>
      <FormGroup
        label="Folder"
        htmlFor={folderID}
        help="Relative to the media root. This is the only setting that decides where this library's files live."
      >
        <div className="rs-row">
          <TextField.Root
            id={folderID}
            value={library.folder}
            onChange={(e) => onChange({ folder: e.target.value })}
          />
          <Button
            variant="soft"
            aria-label={`Browse for the ${library.name} folder`}
            onClick={() => setPickingFolder(true)}
          >
            <FolderSearch size={16} aria-hidden="true" />
            Browse
          </Button>
        </div>
      </FormGroup>
      <FolderPicker
        open={pickingFolder}
        onOpenChange={setPickingFolder}
        libraryKey={library.key}
        title={`Choose the ${library.name} folder`}
        initialDir={library.folder}
        onPick={(path) => onChange({ folder: path })}
      />
      <p className="adm-hint">
        Full path:{" "}
        <code className="adm-path">{resolvedPath(root, library.folder)}</code>
      </p>
      <FormGroup
        label="Content"
        help="Built-in libraries keep their content type."
      >
        <select
          value={library.content}
          disabled={library.builtin}
          onChange={(e) => onChange({ content: e.target.value })}
        >
          {Object.entries(contentLabels).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </select>
      </FormGroup>
      <FormGroup
        label="Naming preset"
        help="How folders and files are named inside this library's folder."
      >
        <select
          value={library.preset}
          onChange={(e) => onChange({ preset: e.target.value })}
        >
          {Object.entries(presetLabels).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </select>
      </FormGroup>
      {library.preset === "custom" && (
        <>
          <FormGroup label="Movie template">
            <TextField.Root
              value={library.movie_template}
              onChange={(e) => onChange({ movie_template: e.target.value })}
            />
          </FormGroup>
          <FormGroup label="Series template">
            <TextField.Root
              value={library.series_template}
              onChange={(e) => onChange({ series_template: e.target.value })}
            />
          </FormGroup>
          <FormGroup label="Episode template">
            <TextField.Root
              value={library.episode_template}
              onChange={(e) => onChange({ episode_template: e.target.value })}
            />
          </FormGroup>
        </>
      )}
      <FormGroup
        label="Scan folders"
        help="Read-only sources used to discover files that already exist. Leave the default to scan this library's own folder."
      >
        <div className="rs-stack">
          {roots.length === 0 && (
            <p className="adm-hint">
              No scan folders yet. Saving keeps the default.
            </p>
          )}
          {roots.map((scanRoot, index) => (
            <div className="rs-row" key={`${scanRoot.path}-${index}`}>
              <TextField.Root
                aria-label={`Scan folder ${index + 1}`}
                value={scanRoot.path}
                onChange={(e) =>
                  onChange({
                    scan_roots: roots.map((root, n) =>
                      n === index ? { ...root, path: e.target.value } : root,
                    ),
                  })
                }
              />
              <Button
                variant="soft"
                aria-label={`Browse for scan folder ${index + 1}`}
                onClick={() => setPicking(index)}
              >
                <FolderSearch size={16} aria-hidden="true" />
                Browse
              </Button>
              {scanRoot.default && <span className="adm-hint">Default</span>}
              {!scanRoot.available && (
                <span className="adm-hint">Unavailable</span>
              )}
              <Button
                variant="soft"
                color="red"
                onClick={() =>
                  onChange({
                    scan_roots: roots.filter((_, n) => n !== index),
                  })
                }
              >
                Remove
              </Button>
            </div>
          ))}
          <Button variant="soft" onClick={() => setPicking(roots.length)}>
            <Plus size={16} aria-hidden="true" />
            Add scan folder
          </Button>
        </div>
      </FormGroup>
      <FolderPicker
        open={picking !== null}
        onOpenChange={(open) => {
          if (!open) setPicking(null);
        }}
        libraryKey={library.key}
        initialDir={
          picking !== null && picking < roots.length
            ? roots[picking].path
            : library.folder
        }
        onPick={(path) => {
          if (picking === null) return;
          onChange({
            scan_roots:
              picking < roots.length
                ? roots.map((root, n) =>
                    n === picking ? { ...root, path } : root,
                  )
                : [...roots, { path, available: true, default: false }],
          });
        }}
      />
    </section>
  );
}
