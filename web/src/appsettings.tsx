// App download & one-click install page inside the unified Web Settings window (manage.tsx) when
// opened in a regular browser outside the desktop app. Desktop client preferences and per-server
// controls live in the local lightweight mygo://localhost pages (#console + #prefs).
import { Download, ExternalLink } from "lucide-react";
import { type ComponentType, type ReactNode, useState } from "react";
import {
  appDownload,
  appInstallCommand,
  appInstallScript,
  detectDesktopOS,
  formatAppSize,
  RELEASES_URL,
  type DesktopOS,
} from "./appdownload";
import { Code } from "./chat/hl";
import { useUpdate } from "./data";
import { t, useLang } from "./i18n";
import { Field } from "./rows";
import { Segmented } from "./segmented";
import { CopyKey } from "./ui";

export type SettingsHeadProps = { name: ReactNode; figures?: ReactNode; keys?: ReactNode; avatar?: ReactNode };
export type SettingsBlockProps = { title?: ReactNode; children: ReactNode };

function FieldLabel({ title, sub }: { title: ReactNode; sub?: ReactNode }) {
  if (!sub) return <>{title}</>;
  return (
    <span className="flex min-w-0 flex-col">
      <span className="truncate">{title}</span>
      <span className="truncate text-xs text-ink-3">{sub}</span>
    </span>
  );
}

const LINK_KEY =
  "g-press inline-flex h-8 shrink-0 items-center justify-center gap-1.5 rounded-md px-2.5 text-sm whitespace-nowrap text-ink hover:g-picked pointer-coarse:h-10";

/** Browser-only App page inside Settings: direct download, GitHub Releases link, and OS-switched
 *  one-click install commands/scripts. */
export function AppDownloadPage({
  Head,
  Block,
  pwa,
}: {
  Head: ComponentType<SettingsHeadProps>;
  Block: ComponentType<SettingsBlockProps>;
  pwa?: ReactNode;
}) {
  useLang();
  const update = useUpdate().data;
  const direct = appDownload();
  const [os, setOs] = useState<DesktopOS>(() => detectDesktopOS());
  const installCmd = appInstallCommand(os);
  const scriptUrl = appInstallScript(os);

  return (
    <div className="@container flex flex-col">
      <Head name={t("app.settings")} figures={<span>{t("app.notInApp")}</span>} />
      <Block title={t("app.downloadTitle")}>
        {direct && (
          <Field label={<FieldLabel title={direct.os} sub={formatAppSize(direct, update?.appSizes)} />}>
            <a href={direct.url} className={LINK_KEY}>
              <Download size={14} aria-hidden />
              <span>{t("app.downloadKey")}</span>
            </a>
          </Field>
        )}
        <Field label={<FieldLabel title={t("app.githubReleases")} sub="kumoSleeping/Iridium" />}>
          <a href={RELEASES_URL} target="_blank" rel="noreferrer" className={LINK_KEY}>
            <span>{t("app.openReleases")}</span>
            <ExternalLink size={14} aria-hidden />
          </a>
        </Field>
      </Block>

      <Block title={t("app.oneClickInstall")}>
        <Field label={t("app.installOs")}>
          <Segmented
            label={t("app.installOs")}
            value={os}
            onChange={(v) => setOs(v as DesktopOS)}
            items={[
              { v: "macos" as const, label: "macOS", icon: <span className="text-xs whitespace-nowrap">macOS</span> },
              { v: "linux" as const, label: "Linux", icon: <span className="text-xs whitespace-nowrap">Linux</span> },
              { v: "windows" as const, label: "Windows", icon: <span className="text-xs whitespace-nowrap">Windows</span> },
            ]}
          />
        </Field>
        <Field label={os === "windows" ? "PowerShell" : "Shell"}>
          <a
            href={scriptUrl}
            target="_blank"
            rel="noreferrer"
            className="g-press inline-flex h-7 items-center gap-1 rounded-md px-2 text-xs text-ink-3 hover:g-picked hover:text-ink"
          >
            <span>{os === "windows" ? "install.ps1" : "install.sh"}</span>
            <ExternalLink size={12} aria-hidden />
          </a>
          <CopyKey text={installCmd} />
        </Field>
        <pre className="no-bar m-0 ml-2.5 overflow-x-auto px-3 py-2 font-mono text-xs leading-5 whitespace-nowrap text-ink shadow-[inset_1px_0_0_var(--edge)] select-all">
          <code>
            <Code text={installCmd} lang={os === "windows" ? "powershell" : "sh"} />
          </code>
        </pre>
      </Block>
      {pwa}
    </div>
  );
}
