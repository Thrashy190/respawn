import { writeFileSync } from "node:fs";
import { join } from "node:path";
import react from "@vitejs/plugin-react";
import type { Plugin } from "vite";
import { defineConfig } from "vitest/config";

/** A build empties dist/, and Go's embed needs it to exist in a fresh clone: put .gitkeep back. */
function keepDist(): Plugin {
  return {
    name: "keep-dist",
    apply: "build",
    closeBundle() {
      writeFileSync(join(import.meta.dirname, "dist", ".gitkeep"), "");
    },
  };
}

export default defineConfig({
  plugins: [react(), keepDist()],
  // The page may only load files from Respawn itself (Content-Security-Policy), so none are written inside others
  build: { assetsInlineLimit: 0 },
  // `make web-dev` serves the app with hot reload; the data comes from a running Respawn
  server: { port: 5173, proxy: { "/api": "http://127.0.0.1:8080", "/auth": "http://127.0.0.1:8080" } },
  test: { environment: "node" },
});
