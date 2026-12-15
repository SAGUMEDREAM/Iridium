import { copyFileSync, readdirSync, readFileSync, renameSync, writeFileSync } from "node:fs";
import { brotliDecompressSync, gzipSync } from "node:zlib";

const output = new URL("../../internal/desktop/assets/ui/", import.meta.url);
renameSync(new URL("app.html", output), new URL("index.html", output));
copyFileSync(new URL("../public/theme.js", import.meta.url), new URL("theme.js", output));
writeFileSync(new URL(".gitkeep", output), "");

// Guard appwin against re-coupling to main-app i18n dictionaries, store, or @tanstack/query-core:
// one file, none of their marks in it.
const assets = new URL("assets/", output);
const jsFiles = readdirSync(assets).filter((f) => f.endsWith(".js.br"));
if (jsFiles.length !== 1) {
  throw new Error(`appwin expected 1 JS bundle, got ${jsFiles.length}: ${jsFiles.join(", ")}`);
}
const jsPath = new URL(jsFiles[0], assets);
const raw = brotliDecompressSync(readFileSync(jsPath));
// Its size said as text, with no mark to be past (kumo #256; as scripts/sizes.mjs).
process.stdout.write(`appwin ${(raw.length / 1024).toFixed(1)}KB, ${(gzipSync(raw, { level: 9 }).length / 1024).toFixed(1)}KB gzipped\n`);
const code = raw.toString("utf8");
for (const leaked of ["session.new", "needsElsewhere", "replaceEqualDeep", "QueryClient"]) {
  if (code.includes(leaked)) {
    throw new Error(`appwin JS bundle leaked main-app dependency marker: ${leaked}`);
  }
}
