// The desktop app's own pages (src/appwin, docs/app.md): built apart from the web app into
// internal/desktop/assets/ui, which the app embeds. npm run build:app.
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { resolve } from "node:path";
import { defineConfig } from "vite";
import { precompress } from "./precompress.ts";

export default defineConfig({
  plugins: [react(), tailwindcss(), precompress()],
  publicDir: false,
  build: {
    outDir: resolve(import.meta.dirname, "../internal/desktop/assets/ui"),
    emptyOutDir: true,
    chunkSizeWarningLimit: 2048, // scripts/finish-app-build.mjs says its size
    rollupOptions: {
      input: { index: resolve(import.meta.dirname, "app.html") },
      // One file: Streamdown's own lazy parts (its diagram and colour hooks, never used here) inline.
      output: { codeSplitting: false },
    },
  },
  resolve: {
    alias: {
      // As the web app's (vite.config.ts): Streamdown's rehype-raw, turned off, not bundled.
      "rehype-raw": `${import.meta.dirname}/src/chat/no-raw.ts`,
    },
  },
});
