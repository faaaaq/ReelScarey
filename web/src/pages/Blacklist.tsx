import { useState } from "react";
import { Button } from "@radix-ui/themes";
import { Ban, Plus, Trash2 } from "lucide-react";
import { Link } from "react-router-dom";
import {
  api,
  messageFor,
  type ReleaseBlacklistEntry,
  type ReleaseExclusion,
} from "../api";
import { PageHeading, RequestState } from "../components";
import {
  Alert,
  EmptyState,
  Label,
  Modal,
  ModalClose,
  PageBody,
  Table,
  formatTimestamp,
} from "../ui";
import { useResource } from "../useResource";
import "./Admin.css";

function protocolLabel(protocol: ReleaseBlacklistEntry["protocol"]) {
  return protocol === "usenet" ? "Usenet" : "Torrent";
}

// Library release rules are owner-written words or phrases. Unlike the
// blacklist below, they are not tied to one release identity: any release whose
// title contains the phrase is ineligible for that library's automatic grabs.
function ExclusionRules() {
  const rules = useResource<{ items: ReleaseExclusion[] }>(
    "/releases/exclusions",
  );
  const libraries = useResource<{
    libraries: { key: string; name: string; titles: number }[];
  }>("/organization");
  const [library, setLibrary] = useState("");
  const [pattern, setPattern] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [removing, setRemoving] = useState<ReleaseExclusion>();

  const libraryItems = libraries.data?.libraries ?? [];
  const selected = library || libraryItems[0]?.key || "";
  const items = rules.data?.items ?? [];
  const nameFor = (key: string) =>
    libraryItems.find((item) => item.key === key)?.name ?? key;

  async function add() {
    if (busy || !selected || !pattern.trim()) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await api("/releases/exclusions", {
        method: "POST",
        body: JSON.stringify({
          library_key: selected,
          pattern: pattern.trim(),
        }),
      });
      setNotice(`Added “${pattern.trim()}” to ${nameFor(selected)}.`);
      setPattern("");
      rules.reload();
    } catch (e) {
      setError(messageFor(e));
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    if (!removing || busy) return;
    setBusy(true);
    setError("");
    try {
      await api(`/releases/exclusions/${removing.id}`, { method: "DELETE" });
      setNotice(
        `Removed “${removing.pattern}” from ${nameFor(removing.library_key)}.`,
      );
      setRemoving(undefined);
      rules.reload();
    } catch (e) {
      setError(messageFor(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="rs-stack" aria-labelledby="release-rules-heading">
      <h2 id="release-rules-heading">Library release rules</h2>
      <p className="rs-muted rs-small">
        Words or phrases that make a release ineligible for automatic grabs in
        one library, such as <code>cam</code>, <code>german dl</code> or{" "}
        <code>readnfo</code>. Matching uses whole words, ignores case and
        punctuation, and applies when the release is evaluated — scheduled
        searches, the release feed check and announces. A title’s library
        decides which rules apply, and a manual release pick is always your
        explicit choice.
      </p>
      <RequestState
        loading={rules.loading || libraries.loading}
        error={rules.error || libraries.error}
        code={rules.code}
        retry={() => {
          rules.reload();
          libraries.reload();
        }}
      />
      {notice && <Alert kind="success">{notice}</Alert>}
      {error && (
        <Alert kind="danger" role="alert">
          {error}
        </Alert>
      )}
      {libraryItems.length > 0 && (
        <form
          className="blk-rule-form"
          onSubmit={(event) => {
            event.preventDefault();
            void add();
          }}
        >
          <label htmlFor="rule-library">Library</label>
          <select
            id="rule-library"
            value={selected}
            onChange={(event) => setLibrary(event.target.value)}
          >
            {libraryItems.map((item) => (
              <option key={item.key} value={item.key}>
                {item.name}
              </option>
            ))}
          </select>
          <label htmlFor="rule-pattern">Word or phrase</label>
          <input
            id="rule-pattern"
            value={pattern}
            maxLength={80}
            placeholder="e.g. cam"
            onChange={(event) => setPattern(event.target.value)}
          />
          <Button type="submit" disabled={busy || !pattern.trim()}>
            <Plus size={14} aria-hidden="true" />
            {busy ? "Saving…" : "Add rule"}
          </Button>
        </form>
      )}
      {rules.data && !items.length && (
        <p className="rs-muted rs-small">
          No custom rules yet. Releases are only filtered by each title’s
          quality profile.
        </p>
      )}
      {items.length > 0 && (
        <Table label="Library release rules">
          <thead>
            <tr>
              <th scope="col">Library</th>
              <th scope="col">Word or phrase</th>
              <th scope="col">Added</th>
              <th scope="col">Actions</th>
            </tr>
          </thead>
          <tbody>
            {items.map((item) => (
              <tr key={item.id}>
                <td>{nameFor(item.library_key)}</td>
                <td>
                  <code>{item.pattern}</code>
                </td>
                <td className="blk-time">{formatTimestamp(item.created_at)}</td>
                <td className="blk-actions">
                  <Button
                    size="1"
                    variant="soft"
                    color="red"
                    aria-label={`Remove ${item.pattern}`}
                    onClick={() => {
                      setError("");
                      setNotice("");
                      setRemoving(item);
                    }}
                  >
                    <Trash2 size={14} aria-hidden="true" />
                    Remove
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
      <Modal
        open={!!removing}
        onOpenChange={(open) => {
          if (!open && !busy) setRemoving(undefined);
        }}
        title="Remove this release rule?"
        description={removing?.pattern}
        footer={
          <>
            <ModalClose>
              <Button variant="soft" color="gray" disabled={busy}>
                Cancel
              </Button>
            </ModalClose>
            <Button color="red" disabled={busy} onClick={() => void remove()}>
              {busy ? "Removing…" : "Remove rule"}
            </Button>
          </>
        }
      >
        <p>
          Removing the rule lets matching releases qualify for automatic grabs
          in {removing ? nameFor(removing.library_key) : "this library"} again.
          Nothing already downloaded or imported changes.
        </p>
      </Modal>
    </section>
  );
}

export function ReleaseBlacklist() {
  const resource = useResource<{ items: ReleaseBlacklistEntry[] }>(
    "/releases/blacklist",
  );
  const [removing, setRemoving] = useState<ReleaseBlacklistEntry>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  async function remove() {
    if (!removing || busy) return;
    setBusy(true);
    setError("");
    try {
      await api(`/releases/blacklist/${removing.id}`, { method: "DELETE" });
      setNotice(
        `Removed “${removing.title}” from the blacklist. Automatic searches may try it again.`,
      );
      setRemoving(undefined);
      resource.reload();
    } catch (e) {
      setError(messageFor(e));
    } finally {
      setBusy(false);
    }
  }

  const items = resource.data?.items ?? [];
  return (
    <>
      <PageBody>
        <PageHeading
          title="Release blacklist"
          description="Owner-written words or phrases reject releases for one library, and individual releases blocked after a terminal failure are listed below. Automatic searches skip both."
        />
        <ExclusionRules />
        <h2>Blocked releases</h2>
        <p className="rs-muted rs-small">
          Releases blocked automatically after a terminal download or import
          failure. ReelScarey skips these entries in automatic searches until
          they expire or you remove them.
        </p>
        <RequestState
          loading={resource.loading}
          error={resource.error}
          code={resource.code}
          retry={resource.reload}
        />
        {notice && <Alert kind="success">{notice}</Alert>}
        {resource.data && !items.length && (
          <EmptyState icon={Ban} title="No blocked releases">
            Releases are blocked automatically after terminal failures, such as
            a failed import or a download the client reports as failed. Blocked
            releases appear here and can be removed when the underlying problem
            is fixed. Nothing is blocked right now.
          </EmptyState>
        )}
        {items.length > 0 && (
          <>
            <p className="rs-muted rs-small">
              {items.length === 1
                ? "1 blacklist entry."
                : `${items.length} blacklist entries.`}{" "}
              Entries whose expiry has passed no longer block releases; expired
              rows stay listed until removed.
            </p>
            <Table label="Blocked releases">
              <thead>
                <tr>
                  <th scope="col">Title</th>
                  <th scope="col">Protocol</th>
                  <th scope="col">Indexer</th>
                  <th scope="col">Reason</th>
                  <th scope="col">Added</th>
                  <th scope="col">Expires</th>
                  <th scope="col">Actions</th>
                </tr>
              </thead>
              <tbody>
                {items.map((entry) => (
                  <tr key={entry.id}>
                    <td className="blk-title">{entry.title}</td>
                    <td>
                      <Label
                        kind={entry.protocol === "usenet" ? "info" : "default"}
                      >
                        {protocolLabel(entry.protocol)}
                      </Label>
                    </td>
                    <td>{entry.indexer || "Unknown indexer"}</td>
                    <td className="blk-reason">{entry.reason}</td>
                    <td className="blk-time">
                      {formatTimestamp(entry.created_at)}
                    </td>
                    <td className="blk-time">
                      {entry.expires_at === 0
                        ? "Permanent"
                        : entry.expires_at * 1000 <= Date.now()
                          ? `${formatTimestamp(entry.expires_at)} (expired)`
                          : formatTimestamp(entry.expires_at)}
                    </td>
                    <td className="blk-actions">
                      <Button
                        size="1"
                        variant="soft"
                        color="red"
                        onClick={() => {
                          setError("");
                          setNotice("");
                          setRemoving(entry);
                        }}
                      >
                        <Trash2 size={14} aria-hidden="true" />
                        Remove
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </Table>
            <p className="rs-muted rs-small">
              Removing an entry does not retry the download. Use{" "}
              <Link to="/releases">Releases</Link> to search again when you
              choose to.
            </p>
          </>
        )}
      </PageBody>
      <Modal
        open={!!removing}
        onOpenChange={(open) => {
          if (!open && !busy) setRemoving(undefined);
        }}
        title="Remove this release from the blacklist?"
        description={
          removing
            ? `${removing.title} (${protocolLabel(removing.protocol)}${
                removing.indexer ? `, ${removing.indexer}` : ""
              })`
            : undefined
        }
        footer={
          <>
            <ModalClose>
              <Button variant="soft" color="gray" disabled={busy}>
                Cancel
              </Button>
            </ModalClose>
            <Button color="red" disabled={busy} onClick={() => void remove()}>
              {busy ? "Removing…" : "Remove entry"}
            </Button>
          </>
        }
      >
        <p>
          This only clears the block. It does not start a new download and does
          not change files already imported into the library.
        </p>
        {error && (
          <Alert kind="danger" role="alert">
            {error}
          </Alert>
        )}
      </Modal>
    </>
  );
}
