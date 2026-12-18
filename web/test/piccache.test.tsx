// Regression tests for mobile blank-white avatar bug:
// KeptBitmap (<canvas>) is a transient frame-0 placeholder only; once native <img> loads,
// the <canvas> unmounts so persistent sidebar/top-bar avatars never stay blank after mobile
// backgrounding or GPU context loss. While mounted, KeptBitmap redraws on visibilitychange /
// pageshow / contextrestored and falls back to <img> if the bitmap or 2D context is lost.
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { Face } from "../src/chat/channel/face";
import { keepPicBitmap, keptPicAny, keptPicExact, KeptBitmap } from "../src/piccache";
import { setCarried } from "../src/store";
import { Avatar } from "../src/ui";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let host: HTMLDivElement;
let root: Root;

function makeBitmap(size: number): ImageBitmap & { width: number; height: number } {
  const b = {
    width: size,
    height: size,
    close() {
      b.width = 0;
      b.height = 0;
    },
  };
  return b as unknown as ImageBitmap & { width: number; height: number };
}

function stubLoadedImg(img: HTMLImageElement) {
  Object.defineProperty(img, "naturalWidth", { value: 128, configurable: true });
  Object.defineProperty(img, "naturalHeight", { value: 128, configurable: true });
}

beforeEach(() => {
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

test("Face hands off from frame-0 KeptBitmap to native <img> after load even on exact cache hit", async () => {
  vi.stubGlobal("createImageBitmap", async (_img: HTMLImageElement, _sx: number, _sy: number, _sw: number, _sh: number, opts?: { resizeWidth?: number }) => makeBitmap(opts?.resizeWidth ?? 36));

  const id = "face-handoff-1";
  const hash = "aa11bb22cc33";
  setCarried("faces", { [id]: hash });

  // First mount populates exact-size bitmap in piccache.
  await act(async () => root.render(<Face id={id} agent="claude" size={36} />));
  const img1 = host.querySelector<HTMLImageElement>("img")!;
  stubLoadedImg(img1);
  await act(async () => {
    img1.dispatchEvent(new Event("load"));
    await Promise.resolve();
  });
  expect(keptPicExact(`/v1/internal/channels/${id}/avatar?v=${hash}`, 36)).toBeDefined();
  expect(host.querySelector("canvas")).toBeNull();
  expect(host.querySelector("img")?.className).not.toContain("opacity-0");

  // Remount at exact same size: frame 0 shows <canvas> AND keeps <img> mounted to take over.
  await act(async () => root.render(null));
  await act(async () => root.render(<Face id={id} agent="claude" size={36} />));
  expect(host.querySelector("canvas")).not.toBeNull();
  const img2 = host.querySelector<HTMLImageElement>("img");
  expect(img2).not.toBeNull();
  expect(img2!.className).toContain("opacity-0");

  // Once <img> loads (from HTTP cache), <canvas> unmounts and <img> is visible with 0 canvases at rest.
  stubLoadedImg(img2!);
  await act(async () => {
    img2!.dispatchEvent(new Event("load"));
    await Promise.resolve();
  });
  expect(host.querySelector("canvas")).toBeNull();
  const finalImg = host.querySelector<HTMLImageElement>("img");
  expect(finalImg).not.toBeNull();
  expect(finalImg!.className).not.toContain("opacity-0");
});

test("Avatar hands off from frame-0 KeptBitmap to native <img> after load and never regresses to <canvas> on rerender", async () => {
  vi.stubGlobal("createImageBitmap", async (_img: HTMLImageElement, _sx: number, _sy: number, _sw: number, _sh: number, opts?: { resizeWidth?: number }) => makeBitmap(opts?.resizeWidth ?? 18));

  const src = "/v1/internal/apps/home/logins/kumo/avatar?v=bb22cc33dd44";

  // First mount: loads native <img> and populates exact bitmap.
  await act(async () => root.render(<Avatar src={src} name="kumo" size={18} />));
  const img1 = host.querySelector<HTMLImageElement>(`img[src="${src}"]`)!;
  stubLoadedImg(img1);
  await act(async () => {
    img1.dispatchEvent(new Event("load"));
    await Promise.resolve();
  });
  expect(keptPicExact(src, 18)).toBeDefined();

  // Rerendering the already-loaded Avatar (e.g. persistent TopRight across channel switches) must NOT swap to <canvas>.
  await act(async () => root.render(<Avatar src={src} name="kumo" size={18} className="ring-1" />));
  expect(host.querySelector("canvas")).toBeNull();
  expect(host.querySelector(`img[src="${src}"]`)?.className).not.toContain("opacity-0");

  // Remount at exact same size: frame 0 shows <canvas> + hidden <img>, then hands off to <img> on load.
  await act(async () => root.render(null));
  await act(async () => root.render(<Avatar src={src} name="kumo" size={18} />));
  expect(host.querySelector("canvas")).not.toBeNull();
  const img2 = host.querySelector<HTMLImageElement>(`img[src="${src}"]`);
  expect(img2).not.toBeNull();
  expect(img2!.className).toContain("opacity-0");

  stubLoadedImg(img2!);
  await act(async () => {
    img2!.dispatchEvent(new Event("load"));
    await Promise.resolve();
  });
  expect(host.querySelector("canvas")).toBeNull();
  expect(host.querySelector(`img[src="${src}"]`)?.className).not.toContain("opacity-0");
});

test("KeptBitmap redraws on visibilitychange, pageshow, and contextrestored", async () => {
  const drawImage = vi.fn();
  const clearRect = vi.fn();
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({
    drawImage,
    clearRect,
    isContextLost: () => false,
  } as unknown as CanvasRenderingContext2D);

  const b = makeBitmap(36);
  await act(async () => root.render(<KeptBitmap b={b} />));
  expect(drawImage).toHaveBeenCalledTimes(1);

  const canvas = host.querySelector("canvas")!;
  await act(async () => {
    document.dispatchEvent(new Event("visibilitychange"));
  });
  expect(drawImage).toHaveBeenCalledTimes(2);

  await act(async () => {
    window.dispatchEvent(new Event("pageshow"));
  });
  expect(drawImage).toHaveBeenCalledTimes(3);

  await act(async () => {
    canvas.dispatchEvent(new Event("contextrestored"));
  });
  expect(drawImage).toHaveBeenCalledTimes(4);
});

test("Avatar and Face fall back to native <img> when KeptBitmap hits contextlost or a closed ImageBitmap", async () => {
  const bAvatar = makeBitmap(20);
  const bFace = makeBitmap(36);
  let nextBmp = bAvatar;
  vi.stubGlobal("createImageBitmap", async () => nextBmp);

  // Seed cache for Avatar.
  const avatarSrc = "/v1/internal/apps/home/logins/peer/avatar?v=cc33dd44ee55";
  const dummy = document.createElement("img");
  stubLoadedImg(dummy);
  keepPicBitmap(dummy, avatarSrc, 20);
  await Promise.resolve();
  expect(keptPicExact(avatarSrc, 20)).toBe(bAvatar);

  // Mount Avatar -> frame 0 shows <canvas> and hides <img>.
  await act(async () => root.render(<Avatar src={avatarSrc} name="peer" size={20} />));
  const canvas = host.querySelector("canvas")!;
  expect(canvas).not.toBeNull();
  expect(host.querySelector(`img[src="${avatarSrc}"]`)!.className).toContain("opacity-0");

  // Simulate mobile GPU contextlost on the canvas -> cache entry dropped, <canvas> unmounts, <img> becomes visible.
  await act(async () => {
    canvas.dispatchEvent(new Event("contextlost", { cancelable: true }));
  });
  expect(keptPicAny(avatarSrc, 20)).toBeUndefined();
  expect(host.querySelector("canvas")).toBeNull();
  expect(host.querySelector(`img[src="${avatarSrc}"]`)!.className).not.toContain("opacity-0");

  // Seed cache for Face (v1 -> v2 failing peer restart) and make drawImage throw as if GPU texture was purged.
  nextBmp = bFace;
  const v1 = "/v1/internal/nodes/peer/avatar?v=dd44ee55ff66";
  const v2 = "/v1/internal/nodes/peer/avatar?v=ee55ff660077";
  await act(async () => root.render(<Face id="face-ctx-loss" agent="claude" size={36} src={v1} />));
  const v1Img = host.querySelector<HTMLImageElement>(`img[src="${v1}"]`)!;
  stubLoadedImg(v1Img);
  await act(async () => {
    v1Img.dispatchEvent(new Event("load"));
    await Promise.resolve();
  });
  expect(keptPicExact(v1, 36)).toBe(bFace);

  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({
    clearRect: vi.fn(),
    drawImage: () => {
      throw new DOMException("detached", "InvalidStateError");
    },
    isContextLost: () => false,
  } as unknown as CanvasRenderingContext2D);

  // Switch to v2: KeptBitmap fails drawImage, drops dead bitmap, and Face falls back to <img src={v1}> (not blank).
  await act(async () => root.render(<Face id="face-ctx-loss" agent="claude" size={36} src={v2} />));
  expect(keptPicAny(v1, 36)).toBeUndefined();
  expect(host.querySelector("canvas")).toBeNull();
  expect(host.querySelector(`img[src="${v1}"]`)).not.toBeNull();
});

test("keptPicExact and keptPicAny ignore closed ImageBitmaps", async () => {
  const b = makeBitmap(36);
  vi.stubGlobal("createImageBitmap", async () => b);

  const src = "/v1/internal/channels/closed-bmp/avatar?v=ff6600771188";
  const dummy = document.createElement("img");
  stubLoadedImg(dummy);
  keepPicBitmap(dummy, src, 36);
  await Promise.resolve();
  expect(keptPicExact(src, 36)).toBe(b);

  b.close();
  expect(keptPicExact(src, 36)).toBeUndefined();
  expect(keptPicAny(src, 36)).toBeUndefined();
});
