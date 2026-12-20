import { readFile, unlink, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { promisify } from "node:util";
import { brotliCompress, constants } from "node:zlib";
import type { Plugin } from "vite";

const compress = promisify(brotliCompress);

// Both frontends are embedded. Start the largest jobs first and bound the
// number of concurrent quality-11 encoders (and their memory).
export function precompress(): Plugin {
  return {
    name: "iridium-precompress",
    apply: "build",
    async writeBundle({ dir }, bundle) {
      const jobs = Object.values(bundle)
        .filter((item) => /\.(m?js|css|svg|webmanifest|wasm)$/.test(item.fileName))
        .map((item) => ({ path: join(dir!, item.fileName), size: item.type === "chunk" ? item.code.length : item.source.length }))
        .sort((a, b) => a.size - b.size);
      const worker = async () => {
        for (let job; (job = jobs.pop()); ) {
          const bytes = await compress(await readFile(job.path), { params: { [constants.BROTLI_PARAM_QUALITY]: 11 } });
          await writeFile(job.path + ".br", bytes);
          await unlink(job.path);
        }
      };
      await Promise.all(Array.from({ length: 3 }, worker));
    },
  };
}
