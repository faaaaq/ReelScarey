import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  build: {
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes("node_modules")) {
            if (id.includes("@radix-ui")) return "vendor-radix";
            if (id.includes("lucide-react")) return "vendor-icons";
            if (id.includes("react-router")) return "vendor-router";
            if (id.includes("react")) return "vendor-react";
            return "vendor";
          }
        },
      },
    },
  },
  server: {
    proxy: {
      "/api": "http://127.0.0.1:8787",
      "/healthz": "http://127.0.0.1:8787",
      "/readyz": "http://127.0.0.1:8787",
    },
  },
  test: {
    environment: "jsdom",
    // Reuse one jsdom per worker instead of creating a fresh environment for
    // every test file; keeps per-file isolation while cutting environment
    // setup overhead substantially.
    pool: "vmThreads",
    setupFiles: "./src/test/setup.ts",
    restoreMocks: true,
    // The default 5s alarm is too tight for the queue and browsing suites,
    // which take 2-3s locally and exceeded 5s on a loaded CI runner (run
    // 46349859799, six timeouts across Browsing, MusicNowPlaying,
    // MusicOrganizeOptimizeBatch, MusicPlayerWorkspace and
    // MusicPlaylistsWorkspace; all 48 pass locally in 14s).
    testTimeout: 15000,
    // Playwright E2E specs live in web/e2e and run under @playwright/test,
    // never under vitest.
    exclude: ["**/node_modules/**", "e2e/**"],
  },
});
