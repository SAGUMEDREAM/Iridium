// Only used by npm run live. Publish the whole successful build in one
// rename, so neither a compiler error nor a partial write replaces a working UI.
import { zipSync } from "fflate";
import { mkdirSync, readFileSync, readdirSync, renameSync, writeFileSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import type { Plugin } from "vite";

export function publishLive(): Plugin {
  const file = resolve(process.env.IRIDIUM_WEB_LIVE || "node_modules/.iridium/ui.zip");
  const temp = file + "." + process.pid + ".tmp";
  return {
    name: "iridium-live",
    apply: "build",
    buildStart() {
      this.addWatchFile(resolve("public"));
    },
    writeBundle({ dir }, bundle) {
      const files: Record<string, Uint8Array> = Object.create(null);
      for (const name of readdirSync("public", { recursive: true, withFileTypes: true })) {
        if (!name.isFile() || name.name.startsWith(".")) continue;
        const path = join(name.parentPath, name.name);
        files[relative("public", path).replaceAll("\\", "/")] = readFileSync(path);
      }
      for (const key of Object.keys(bundle)) {
        if (key.startsWith(".")) continue;
        files[key] = readFileSync(join(dir!, key));
      }
      if (!files["index.html"]) this.error("Live build has no index.html");
      const data = zipSync(files, { level: 0, mtime: new Date(2000, 0, 1) });
      mkdirSync(dirname(file), { recursive: true });
      writeFileSync(temp, data);
      renameSync(temp, file);
      this.info("Published " + file);
    },
  };
}
