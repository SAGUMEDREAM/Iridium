import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, test } from "vitest";
import { Linked, LinkFiles } from "../src/chat/files";
import type { FileRef } from "../src/api/types.gen";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

test("an image named by a text link opens the image viewer with its scoped file URL", async () => {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  const file = { ref: "image-ref", path: "ir:image-ref", name: "shot.png", size: 16, mime: "image/png", kind: "image", mtime: 123 } as FileRef;
  try {
    await act(async () => root.render(<LinkFiles session="session-one" files={[file]}><Linked id="image-ref" label="Open screenshot" inline /></LinkFiles>));
    expect(host.querySelector("a[download]")).toBeNull();
    const button = host.querySelector("button")!;
    expect(button.textContent).toContain("Open screenshot");
    await act(async () => button.click());
    const image = document.querySelector('[role="dialog"] img');
    expect(image).not.toBeNull();
    expect(image!.getAttribute("src")).toContain("session-one");
    expect(image!.getAttribute("src")).toContain("image-ref");
    expect(image!.getAttribute("src")).not.toContain("download");
  } finally {
    await act(async () => root.unmount());
    host.remove();
  }
});
