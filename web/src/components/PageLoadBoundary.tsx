import { Component, Fragment, type ReactNode } from "react";

// A tab opened before an upgrade can request an old lazy chunk. Keep a clear
// recovery action available instead of leaving the application blank.
export class PageLoadBoundary extends Component<
  { children: ReactNode },
  { failed: boolean }
> {
  state = { failed: false };
  static getDerivedStateFromError() {
    return { failed: true };
  }
  render() {
    if (this.state.failed) {
      return (
        <section className="rs-empty" role="alert">
          <h1>This page could not be loaded</h1>
          <p>Reload to get the current application and try again.</p>
          <button
            type="button"
            className="rs-link-button"
            onClick={() => window.location.reload()}
          >
            Reload application
          </button>
        </section>
      );
    }
    return this.props.children;
  }
}

/** A rejected dynamic import cannot be retried in place: React.lazy keeps the
 * rejected promise, so the only recovery is a full reload that fetches the
 * current chunk manifest. */
function isChunkLoadError(error: unknown) {
  if (!(error instanceof Error)) return false;
  const name = error.name.toLowerCase();
  const message = error.message.toLowerCase();
  return (
    name === "chunkloaderror" ||
    message.includes("failed to fetch dynamically imported module") ||
    message.includes("chunkloaderror") ||
    message.includes("importing a module script failed") ||
    message.includes("loading chunk") ||
    message.includes("loading css chunk")
  );
}

/**
 * Page-level boundary for the rendered route. Ordinary render errors get a
 * route-only retry that keeps the shell mounted. Chunk-load failures (an old
 * tab after a deployment) get the full reload action because retrying
 * React.lazy would re-throw the cached rejection.
 */
export class PageErrorBoundary extends Component<
  { children: ReactNode },
  { failed: boolean; attempt: number; chunkLoad: boolean }
> {
  state = { failed: false, attempt: 0, chunkLoad: false };
  static getDerivedStateFromError(error: unknown) {
    return { failed: true, chunkLoad: isChunkLoadError(error) };
  }
  private retry = () => {
    this.setState((state) => ({ failed: false, attempt: state.attempt + 1 }));
  };
  render() {
    if (this.state.failed) {
      const chunkLoad = this.state.chunkLoad;
      return (
        <section className="rs-empty" role="alert">
          <h1>
            {chunkLoad
              ? "This page could not be loaded"
              : "This page could not be displayed"}
          </h1>
          <p>
            {chunkLoad
              ? "The application was updated while this tab was open. Reload to get the current version."
              : "The rest of ReelScarey is still available. Try loading this page again."}
          </p>
          <button
            type="button"
            className="rs-link-button"
            onClick={chunkLoad ? () => window.location.reload() : this.retry}
          >
            {chunkLoad ? "Reload application" : "Try again"}
          </button>
        </section>
      );
    }
    return <Fragment key={this.state.attempt}>{this.props.children}</Fragment>;
  }
}
