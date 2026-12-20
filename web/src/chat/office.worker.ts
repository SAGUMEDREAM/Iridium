import { parseOffice } from "./office";
import type { OfficeKind } from "./preview-lib";

self.onmessage = ({ data }: MessageEvent<{ bytes: Uint8Array; kind: OfficeKind }>) => {
  try {
    self.postMessage(parseOffice(data.bytes, data.kind));
  } catch (error) {
    const reason = error instanceof Error ? error.message : "";
    self.postMessage(reason === "large" || reason === "locked" ? reason : "invalid");
  }
};
