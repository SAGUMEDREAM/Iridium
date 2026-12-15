import { t } from "../i18n";
import { toast } from "../toast";

// Use the original file, never the cropped thumbnail. PNG works across native clipboards.
async function imagePNG(url: string): Promise<Blob> {
  const response = await fetch(url);
  if (!response.ok) throw new Error("Image unavailable");
  const blob = await response.blob();
  if (blob.type === "image/png") return blob;
  const image = new Image();
  image.src = URL.createObjectURL(blob);
  try {
    await image.decode();
    const canvas = document.createElement("canvas");
    canvas.width = image.naturalWidth;
    canvas.height = image.naturalHeight;
    const context = canvas.getContext("2d");
    if (!context) throw new Error("Canvas unavailable");
    context.drawImage(image, 0, 0);
    return await new Promise<Blob>((resolve, reject) =>
      canvas.toBlob((png) => (png ? resolve(png) : reject(new Error("PNG encoding failed"))), "image/png"),
    );
  } finally {
    URL.revokeObjectURL(image.src);
  }
}

async function writeImage(url: string) {
  const png = imagePNG(url);
  const native = (window as Window & { _irAppCall?: (name: string, data: string) => Promise<unknown> })._irAppCall;
  if (typeof ClipboardItem !== "undefined" && navigator.clipboard?.write) {
    try {
      // WebKit needs the write in the click itself, before the first await.
      return await navigator.clipboard.write([new ClipboardItem({ "image/png": png })]);
    } catch (error) {
      await png;
      if (!native) throw error;
    }
  }
  const blob = await png;
  if (!native) throw new Error("Clipboard unavailable");
  const encoded = await new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result).split(",")[1]!);
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(blob);
  });
  await native("CopyImage", encoded);
}

export function copyImage(url: string) {
  return writeImage(url).then(
    () => toast(t("msg.copied")),
    () => toast(t("msg.copyImageFailed"), { error: true }),
  );
}
