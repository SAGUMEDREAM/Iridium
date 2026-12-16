// Desktop app download and one-click install helpers shared by onboarding (welcome.tsx),
// Settings › App Settings outside the desktop app (appsettings.tsx), and computer join lines (apps.tsx).
export const RELEASES_URL = "https://github.com/kumoSleeping/Iridium/releases/latest";
export const INSTALL_SH = `${RELEASES_URL}/download/install.sh`;
export const INSTALL_PS1 = `${RELEASES_URL}/download/install.ps1`;

export type DesktopOS = "macos" | "linux" | "windows";

export type AppDownload = {
  url: string;
  os: string;
  asset: string;
  fallbackMB: number;
};

/** The desktop app's download for this computer, from the latest release; null: none fits. */
export function appDownload(ua = navigator.userAgent, touch = navigator.maxTouchPoints): AppDownload | null {
  const base = `${RELEASES_URL}/download/`;
  const arm = /arm64|aarch64/i.test(ua);
  if (/Windows/.test(ua)) {
    const asset = `iridium-app-windows-${arm ? "arm64" : "amd64"}.exe`;
    return { url: base + asset, os: "Windows", asset, fallbackMB: arm ? 45 : 49 };
  }
  // A Mac's browser does not say its chip; Apple silicon is the one sold since 2020.
  if (/Macintosh/.test(ua) && touch <= 1) {
    const asset = "iridium-app-darwin-arm64.zip";
    return { url: base + asset, os: "macOS", asset, fallbackMB: 22 };
  }
  if (/Linux/.test(ua) && !/Android/.test(ua)) {
    const asset = `iridium-app-linux-${arm ? "arm64" : "amd64"}`;
    return { url: base + asset, os: "Linux", asset, fallbackMB: arm ? 45 : 48 };
  }
  return null;
}

/** Formats the package size synchronously so the button label never shifts asynchronously. */
export function formatAppSize(d: AppDownload, appSizes?: Record<string, number>): string {
  const bytes = appSizes?.[d.asset];
  const mb = bytes && bytes > 0 ? Math.max(1, Math.round(bytes / (1024 * 1024))) : d.fallbackMB;
  return `${mb} MB`;
}

/** Default desktop OS tab for the one-click install command switcher. */
export function detectDesktopOS(ua = navigator.userAgent): DesktopOS {
  if (/Windows/.test(ua)) return "windows";
  if (/Linux/.test(ua) && !/Android/.test(ua)) return "linux";
  return "macos";
}

/** One-click install command line for each desktop OS. */
export function appInstallCommand(os: DesktopOS): string {
  return os === "windows" ? `irm ${INSTALL_PS1} | iex` : `curl -fsSL ${INSTALL_SH} | sh`;
}

/** Direct URL of the one-click install script for each desktop OS. */
export function appInstallScript(os: DesktopOS): string {
  return os === "windows" ? INSTALL_PS1 : INSTALL_SH;
}
