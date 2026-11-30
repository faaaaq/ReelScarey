# ReelScarey 0.54.60

- The select-mode footer is now the last element of the page body instead of
  sitting above the poster grid. `position: sticky; bottom: 0` only stops an
  element from passing below the viewport; it does not pull it back once the
  page scrolls past it. The bar was therefore only ever visible because the
  library page did not scroll. Spanning the group heading across the full grid
  row (0.54.58) made the page taller, so scrolling to a card carried the bar
  out of view and `Delete selected` became unreachable. As the last child the
  bar's natural position is at the end of the content, which is exactly the
  case sticky bottom handles, so it stays pinned while the grid scrolls.
- Applied to both the music library and the title library, which share the
  component and the same group-heading layout.
- Verified with the full Playwright suite (63 passed), the full vitest suite
  (536 passed), `tsc --noEmit` and `vite build`.

Local validation passed `tsc --noEmit`, `vite build`, the full `vitest run`
suite and the full Playwright suite.
