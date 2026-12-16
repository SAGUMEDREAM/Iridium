// Concept hint popovers (classic circle-exclamation trigger, hover + click) and the unified
// Settings › Guide page written for both humans and AI agents.
import { Popover } from "@base-ui/react/popover";
import { ArrowRight, BookOpen, Check, CircleAlert, Copy, KeyRound, Link2, Monitor, Server } from "lucide-react";
import { useState, type ReactNode } from "react";
import aiGuide from "../../internal/irhelp/guide.md?raw";
import { t, useLang } from "./i18n";
import { Pills } from "./pills";
import { Block } from "./rows";
import { toast } from "./toast";
import { cn, PopoverPortal } from "./ui";

/** Classic circle-exclamation concept hint: opens on hover or click (desktop & touch), shows a
 *  concise formal definition, and optionally links straight to Settings › Guide. */
export function ConceptHint({
  title,
  body,
  compact = false,
  onOpenGuide,
  className,
}: {
  title: string;
  body: string;
  compact?: boolean;
  onOpenGuide?: () => void;
  className?: string;
}) {
  const [open, setOpen] = useState(false);
  return (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Popover.Trigger
        openOnHover
        delay={180}
        closeDelay={140}
        aria-label={title}
        onClick={(e) => e.stopPropagation()}
        className={cn(
          "g-press inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-full text-ink-3 transition-colors hover:g-picked hover:text-ink data-popup-open:g-picked data-popup-open:text-ink",
          compact ? "size-5 justify-center" : "h-6 px-2 text-xs font-normal",
          className,
        )}
      >
        <CircleAlert size={compact ? 12 : 13} aria-hidden className="shrink-0" />
        {!compact && <span>{title}</span>}
      </Popover.Trigger>
      <PopoverPortal>
        <Popover.Positioner side="bottom" align="start" sideOffset={6} collisionPadding={10} className="z-60">
          <Popover.Popup className="g-unfold glass thick float flex w-[min(20rem,calc(100vw-2rem))] flex-col gap-2 rounded-xl p-3.5 text-left text-ink outline-none">
            <div className="flex items-center gap-1.5 text-xs font-semibold text-ink">
              <CircleAlert size={13} aria-hidden className="shrink-0 text-ink-2" />
              <span>{title}</span>
            </div>
            <p className="m-0 text-xs leading-5 text-ink-2">{body}</p>
            {onOpenGuide && (
              <button
                type="button"
                onClick={() => {
                  setOpen(false);
                  onOpenGuide();
                }}
                className="g-press mt-0.5 inline-flex w-fit items-center gap-1 rounded-md px-1.5 py-0.5 -ml-1.5 text-xs font-medium text-ink hover:g-picked"
              >
                <span>{t("concept.openGuide")}</span>
                <ArrowRight size={12} aria-hidden />
              </button>
            )}
          </Popover.Popup>
        </Popover.Positioner>
      </PopoverPortal>
    </Popover.Root>
  );
}

type ConceptCard = {
  icon: typeof Server;
  title: string;
  tag: string;
  desc: string;
  detail: string;
};

/** Unified Guide page under Settings: concise structured overview for humans alongside the single
 *  canonical AI specification shared with `ir api help guide` (internal/irhelp/guide.md). */
export function GuidePage({
  Head,
  onNavigate,
  canCreateLink,
  canSecrets,
}: {
  Head: (p: { name: ReactNode; figures?: ReactNode; keys?: ReactNode }) => ReactNode;
  onNavigate: (tab: string) => void;
  canCreateLink: boolean;
  canSecrets: boolean;
}) {
  const lang = useLang();
  const zh = lang === "zh";
  const [view, setView] = useState<"human" | "ai">("human");
  const [copied, setCopied] = useState(false);
  const aiDoc = aiGuide.trim();

  const copyAi = () => {
    void navigator.clipboard.writeText(aiDoc).then(() => {
      setCopied(true);
      toast(t("guide.copiedAi"));
      setTimeout(() => setCopied(false), 1800);
    });
  };

  const concepts: ConceptCard[] = zh
    ? [
        {
          icon: Server,
          title: "Iridium 节点",
          tag: "本机服务端",
          desc: "当前连接的 Iridium 主程序，承载本机 Agent、会话、权限与凭据。",
          detail: "文件浏览器中显示为「本机 · Iridium」。",
        },
        {
          icon: Monitor,
          title: "电脑（Computer）",
          tag: "远程工作环境",
          desc: t("concept.computerDesc"),
          detail: "路径标识：/@ir/<电脑>@<节点>/<路径>",
        },
        {
          icon: Link2,
          title: "Link（节点互联）",
          tag: "跨服务端协作",
          desc: t("concept.linkDesc"),
          detail: "跨节点标识：<节点>/<频道> · 推荐双向互联",
        },
        {
          icon: KeyRound,
          title: "凭据（Credentials）",
          tag: "加密托管密钥",
          desc: "集中加密保存 API Key 与令牌；仅在命令执行时安全注入并自动脱敏，不进入聊天记录。",
          detail: "可按成员分配使用权限，防止密钥泄露。",
        },
      ]
    : [
        {
          icon: Server,
          title: "Iridium Node",
          tag: "Host server",
          desc: "The running Iridium server hosting local agents, sessions, permissions, and credentials.",
          detail: "Shown as “Local · Iridium” in the file browser.",
        },
        {
          icon: Monitor,
          title: "Computer",
          tag: "Remote workspace",
          desc: t("concept.computerDesc"),
          detail: "Path form: /@ir/<computer>@<node>/<path>",
        },
        {
          icon: Link2,
          title: "Link",
          tag: "Server federation",
          desc: t("concept.linkDesc"),
          detail: "Cross-node ID: <node>/<channel> · Two-way recommended",
        },
        {
          icon: KeyRound,
          title: "Credentials",
          tag: "Sealed secrets",
          desc: "Encrypted storage for tokens and passwords; injected into commands with masked output and never exposed in chat.",
          detail: "Access is scoped per member via the credential roster.",
        },
      ];

  const rows = zh
    ? [
        { dim: "运行形态", comp: "轻量接入脚本，不跑独立服务端", link: "另一台独立运行的 Iridium 服务端" },
        { dim: "提供能力", comp: "授权目录读写 + 远程终端执行", link: "共享 Agent、角色卡与群组频道" },
        { dim: "典型场景", comp: "让当前 Agent 操作你电脑上的代码库", link: "团队或个人多台服务器协同对话与调用" },
        { dim: "入口位置", comp: "设置 › 电脑 › 添加电脑", link: "设置 › Link › 新建 Link" },
      ]
    : [
        { dim: "Runtime", comp: "Lightweight connector script, no server", link: "Independent Iridium server instance" },
        { dim: "Capabilities", comp: "Permitted folders + remote shell", link: "Shared agents, role cards, and group channels" },
        { dim: "Typical use", comp: "Let local agents work in your laptop's repo", link: "Collaborate across servers or team nodes" },
        { dim: "Where to set up", comp: "Settings › Computers › Add computer", link: "Settings › Link › New Link" },
      ];

  const workflows = zh
    ? [
        {
          title: "接入个人电脑（3 步）",
          steps: [
            "进入「设置 › 电脑」，点击「添加电脑」，按需确认开机自启与命令行选项。",
            "复制对应系统（macOS / Linux 或 Windows）的一行命令，在目标电脑终端运行。",
            "接入完成后，即可在文件浏览器左上角「位置」中切换至该电脑，或将其目录设为群组工作区。",
          ],
        },
        {
          title: "建立双向 Link（3 步）",
          steps: [
            "在「设置 › Link」中点击「新建 Link」，填写对方 Iridium 地址，保持默认「双向互联（推荐）」。",
            "勾选本机希望共享给对方的 Agent 与群组，点击创建后生成配对码或确认链接。",
            "在对方 Iridium 的「设置 › 请求」中核对配对码并批准，同时勾选对方回享的资源，双方即完成互联。",
          ],
        },
        {
          title: "外部访问",
          steps: [
            "「设置 › Iridium › 公网访问」打开「启用外部访问」，或运行 ir public on：外部浏览器用签发链接登录，HTTP、HTTPS、IP、域名均可。",
            "本机穿透或反代（Cloudflare Tunnel、本机 frpc、Nginx）：监听保持 127.0.0.1。公网 IP、局域网直连：切到「所有网卡 (0.0.0.0)」。",
            "没有公网 IP：Cloudflare Tunnel 建 HTTPS 隧道。地址为 HTTPS 域名时可绑定通行密钥。",
          ],
        },
      ]
    : [
        {
          title: "Attach a Computer (3 steps)",
          steps: [
            "Open Settings › Computers › Add computer and confirm service/shell options.",
            "Copy the one-line script for macOS/Linux or Windows and run it in the target machine's terminal.",
            "Switch to that computer from the file browser's top-left Location selector or bind its folders to groups.",
          ],
        },
        {
          title: "Establish a Two-way Link (3 steps)",
          steps: [
            "Open Settings › Link › New Link, enter the peer URL, and keep Two-way link (Recommended) selected.",
            "Choose which local agents and groups to share, then create the Link to generate a pairing code or link.",
            "Approve the request under the peer's Settings › Requests and pick reciprocal resources to complete pairing.",
          ],
        },
        {
          title: "External access",
          steps: [
            "Turn on External access under Settings › Iridium › Public access, or run ir public on: outside browsers sign in with issued links, over HTTP or HTTPS, by IP or domain.",
            "Local tunnels and proxies (Cloudflare Tunnel, local frpc, Nginx): keep listening on 127.0.0.1. A public IP or LAN: switch to All interfaces (0.0.0.0).",
            "No public IP: Cloudflare Tunnel gives an HTTPS address. With an HTTPS domain, passkeys can be bound.",
          ],
        },
      ];

  return (
    <div className="flex flex-1 flex-col">
      <Head
        name={t("guide.title")}
        keys={
          <button
            type="button"
            onClick={copyAi}
            className="g-press inline-flex h-7 shrink-0 items-center gap-1.5 rounded-md g-field border border-edge/80 px-2.5 text-xs font-medium text-ink-2 hover:g-picked hover:text-ink"
          >
            {copied ? <Check size={13} aria-hidden /> : <Copy size={13} aria-hidden />}
            <span>{t("guide.copyAi")}</span>
          </button>
        }
      />
      <div className="flex flex-wrap items-center justify-between gap-2 px-1 pb-3">
        <p className="m-0 min-w-0 flex-1 text-xs leading-5 text-ink-3">{t("guide.subtitle")}</p>
        <Pills
          label={t("guide.title")}
          value={view}
          onChange={setView}
          options={[
            { value: "human", label: t("guide.tabHuman") },
            { value: "ai", label: t("guide.tabAi") },
          ]}
        />
      </div>

      {view === "human" ? (
        <>
          <Block title={t("guide.secConcepts")}>
            <div className="grid grid-cols-1 gap-2.5 py-1.5 sm:grid-cols-2">
              {concepts.map((c) => {
                const Icon = c.icon;
                return (
                  <div key={c.title} className="flex flex-col gap-1.5 rounded-xl border border-edge/70 bg-fill/35 p-3">
                    <div className="flex items-center gap-2">
                      <span className="grid size-6 shrink-0 place-items-center rounded-md bg-paper text-ink-2 shadow-2xs">
                        <Icon size={14} aria-hidden />
                      </span>
                      <span className="text-sm font-semibold text-ink">{c.title}</span>
                      <span className="g-tag ml-auto rounded-sm px-1.5 text-[11px] leading-4.5 text-ink-3">{c.tag}</span>
                    </div>
                    <p className="m-0 text-xs leading-5 text-ink-2">{c.desc}</p>
                    <p className="m-0 pt-0.5 font-mono text-[11px] leading-4 text-ink-3">{c.detail}</p>
                  </div>
                );
              })}
            </div>
          </Block>

          <Block title={t("guide.secChoose")}>
            <div className="overflow-x-auto py-1.5">
              <table className="w-full border-collapse text-left text-xs">
                <thead>
                  <tr className="border-b border-edge text-ink-3">
                    <th className="py-2 pr-3 font-medium">{zh ? "对比项" : "Dimension"}</th>
                    <th className="py-2 pr-3 font-medium text-ink">{zh ? "电脑（Computer）" : "Computer"}</th>
                    <th className="py-2 font-medium text-ink">{zh ? "Link（节点互联）" : "Link"}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((r) => (
                    <tr key={r.dim} className="border-b border-edge/50 last:border-b-0">
                      <td className="py-2 pr-3 whitespace-nowrap text-ink-3">{r.dim}</td>
                      <td className="py-2 pr-3 leading-5 text-ink-2">{r.comp}</td>
                      <td className="py-2 leading-5 text-ink-2">{r.link}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="flex flex-wrap items-center gap-2 pt-2 pb-1">
              <button type="button" onClick={() => onNavigate("computers")} className="g-press inline-flex h-7 items-center gap-1 rounded-md g-field px-2.5 text-xs font-medium text-ink hover:g-picked">
                <Monitor size={13} aria-hidden />
                {t("guide.goComputers")}
              </button>
              {canCreateLink && (
                <button type="button" onClick={() => onNavigate("new:link")} className="g-press inline-flex h-7 items-center gap-1 rounded-md g-field px-2.5 text-xs font-medium text-ink hover:g-picked">
                  <Link2 size={13} aria-hidden />
                  {t("guide.goNewLink")}
                </button>
              )}
              {canSecrets && (
                <button type="button" onClick={() => onNavigate("secrets")} className="g-press inline-flex h-7 items-center gap-1 rounded-md g-field px-2.5 text-xs font-medium text-ink hover:g-picked">
                  <KeyRound size={13} aria-hidden />
                  {t("guide.goSecrets")}
                </button>
              )}
            </div>
          </Block>

          <Block title={t("guide.secWorkflows")}>
            <div className="flex flex-col gap-3 py-1.5">
              {workflows.map((w) => (
                <div key={w.title} className="flex flex-col gap-1.5 rounded-xl border border-edge/60 bg-fill/25 p-3">
                  <div className="flex items-center gap-1.5 text-xs font-semibold text-ink">
                    <BookOpen size={13} aria-hidden className="text-ink-3" />
                    <span>{w.title}</span>
                  </div>
                  <ol className="m-0 flex list-decimal flex-col gap-1 pl-4 text-xs leading-5 text-ink-2">
                    {w.steps.map((s) => (
                      <li key={s}>{s}</li>
                    ))}
                  </ol>
                </div>
              ))}
            </div>
          </Block>
        </>
      ) : (
        <Block title={t("guide.secAiRules")}>
          <pre className="no-bar m-0 overflow-x-auto rounded-xl border border-edge/70 bg-fill/35 p-3.5 font-mono text-xs leading-6 whitespace-pre-wrap text-ink select-all">
            {aiDoc}
          </pre>
        </Block>
      )}
    </div>
  );
}
