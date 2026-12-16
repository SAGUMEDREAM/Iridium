// Concept hint popovers (classic circle-exclamation trigger, hover + click) and Settings › 导览:
// a handbook for users (guidetopics.ts), built in the settings' pure-paper design language.
import { Popover } from "@base-ui/react/popover";
import {
  ArrowRight,
  BookOpen,
  ChevronRight,
  CircleAlert,
  Globe,
  KeyRound,
  Link2,
  Monitor,
  Network,
  Server,
  Share2,
  Smartphone,
  Terminal,
  type LucideIcon,
} from "lucide-react";
import { useState, type ReactNode } from "react";
import { guideContent, guideTopicById, type GuideActionTarget, type GuideTopic, type GuideTopicId } from "./guidetopics";
import { t, useLang } from "./i18n";
import { Block, Field, KEY } from "./rows";
import { cn, PopoverPortal } from "./ui";

const TOPIC_VISUAL: Record<GuideTopicId, { icon: LucideIcon; color: string }> = {
  home: { icon: BookOpen, color: "oklch(0.66 0.1 165)" },
  setup: { icon: Terminal, color: "oklch(0.66 0.12 65)" },
  node: { icon: Server, color: "oklch(0.66 0.06 255)" },
  computer: { icon: Monitor, color: "oklch(0.66 0.12 205)" },
  link: { icon: Link2, color: "oklch(0.66 0.12 230)" },
  secrets: { icon: KeyRound, color: "oklch(0.66 0.09 115)" },
  "q-share": { icon: Share2, color: "oklch(0.66 0.12 150)" },
  "q-where": { icon: Smartphone, color: "oklch(0.66 0.11 220)" },
  "q-computer": { icon: Monitor, color: "oklch(0.66 0.12 205)" },
  "q-multiagent": { icon: Network, color: "oklch(0.66 0.12 275)" },
  "q-remote": { icon: Globe, color: "oklch(0.66 0.12 65)" },
  "q-secrets": { icon: KeyRound, color: "oklch(0.66 0.09 115)" },
};

export type GuideAccess = {
  ir?: boolean;
  computers?: boolean;
  createLink?: boolean;
  secrets?: boolean;
  members?: boolean;
};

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

/** A quick scenario question row under 何为 Iridium: pure paper at rest, lifted on hover. */
function ScenarioRow({ topic, onOpen }: { topic: GuideTopic; onOpen: () => void }) {
  const { icon: Icon, color } = TOPIC_VISUAL[topic.id];
  return (
    <button
      type="button"
      onClick={onOpen}
      className="g-press relative flex w-full min-w-0 items-start gap-3 rounded-md px-2.5 py-2 text-left hover:g-picked-row"
    >
      <span className="mt-0.5 grid size-5 shrink-0 place-items-center">
        <Icon size={15} aria-hidden style={{ color }} />
      </span>
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="text-sm font-medium leading-5 text-ink">{topic.title}</span>
        <span className="text-xs leading-5 text-ink-3">{topic.summary}</span>
      </span>
      <ChevronRight size={15} aria-hidden className="mt-0.5 shrink-0 text-ink-4" />
    </button>
  );
}

/** A handbook chapter row: pure paper at rest, lifted via g-picked-row on hover, with a color-matched
 *  line icon, role tag, concise summary, and optional capability highlights. */
function TopicRow({ topic, onOpen }: { topic: GuideTopic; onOpen: () => void }) {
  const { icon: Icon, color } = TOPIC_VISUAL[topic.id];
  return (
    <button
      type="button"
      onClick={onOpen}
      className="g-press relative flex w-full min-w-0 items-start gap-3 rounded-md px-2.5 py-2.5 text-left hover:g-picked-row"
    >
      <span className="mt-0.5 grid size-5 shrink-0 place-items-center">
        <Icon size={16} aria-hidden style={{ color }} />
      </span>
      <span className="flex min-w-0 flex-1 flex-col gap-1">
        <span className="flex flex-wrap items-center gap-1.5">
          <span className="text-sm font-medium text-ink">{topic.title}</span>
          <span className="g-tag rounded-sm px-1.5 text-[11px] leading-4.5 text-ink-3">{topic.tag}</span>
        </span>
        <span className="text-xs leading-5 text-ink-2">{topic.summary}</span>
        {topic.highlights && topic.highlights.length > 0 && (
          <span className="flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-[11px] leading-4 text-ink-3">
            {topic.highlights.map((h, i) => (
              <span key={h} className="inline-flex items-center gap-1.5">
                {i > 0 && <span aria-hidden className="text-ink-4">·</span>}
                <span>{h}</span>
              </span>
            ))}
          </span>
        )}
      </span>
      <ChevronRight size={15} aria-hidden className="mt-1 shrink-0 text-ink-4" />
    </button>
  );
}

function canOpenTarget(target: GuideActionTarget, access?: GuideAccess): boolean {
  if (!access) return false;
  if (target === "ir") return !!access.ir;
  if (target === "computers") return !!access.computers;
  if (target === "new:link") return !!access.createLink;
  if (target === "members") return !!access.members;
  return !!access.secrets;
}

/** Settings › 导览 (kumo #318, #336, #361, #394, #396, #398): handbook homepage opening with
 *  "何为 Iridium" and scenario-based entry questions, followed by full chapters and quick compare. */
export function GuidePage({
  Head,
  onOpen,
  onJump,
  access,
}: {
  Head: (p: { name: ReactNode; figures?: ReactNode; keys?: ReactNode }) => ReactNode;
  onOpen: (x: string) => void;
  onJump?: (tab: string) => void;
  access?: GuideAccess;
}) {
  const lang = useLang();
  const content = guideContent(lang);
  const allShortcuts: { target: GuideActionTarget; label: string; icon: LucideIcon; color: string }[] = [
    { target: "ir", label: t("guide.goPublic"), icon: Server, color: TOPIC_VISUAL.node.color },
    { target: "computers", label: t("guide.goComputers"), icon: Monitor, color: TOPIC_VISUAL.computer.color },
    { target: "new:link", label: t("guide.goNewLink"), icon: Link2, color: TOPIC_VISUAL.link.color },
    { target: "secrets", label: t("guide.goSecrets"), icon: KeyRound, color: TOPIC_VISUAL.secrets.color },
  ];
  const shortcuts = allShortcuts.filter((s) => canOpenTarget(s.target, access));

  return (
    <div className="flex flex-1 flex-col">
      <Head name={t("guide.title")} />

      <Block title={t("guide.secWhat")}>
        <div className="mx-2.5 mt-0.5 mb-2.5 pl-3 shadow-[inset_2px_0_0_var(--edge)] select-text">
          <p className="m-0 text-sm leading-6 text-ink">{content.definition}</p>
        </div>
        <p className="m-0 px-2.5 pb-1.5 text-xs leading-5 text-ink-3 select-text">{content.bridge}</p>
        {content.scenarios.map((sc) => (
          <ScenarioRow key={sc.id} topic={sc} onOpen={() => onOpen("g:" + sc.id)} />
        ))}
      </Block>

      <Block title={t("guide.secHandbook")}>
        {content.chapters.map((topic) => (
          <TopicRow key={topic.id} topic={topic} onOpen={() => onOpen("g:" + topic.id)} />
        ))}
      </Block>

      <Block title={t("guide.secChoose")}>
        <div className="flex flex-col px-2.5 pt-1 pb-1.5 select-text">
          <div className="grid grid-cols-[3.5rem_minmax(0,1fr)_minmax(0,1fr)] gap-x-3 border-b border-edge pb-1.5 text-xs font-medium">
            <span className="text-ink-3">{t("guide.dim")}</span>
            <span className="text-ink">{t("guide.colComputer")}</span>
            <span className="text-ink">{t("guide.colLink")}</span>
          </div>
          {content.compare.map((row) => (
            <div
              key={row.dim}
              className="grid grid-cols-[3.5rem_minmax(0,1fr)_minmax(0,1fr)] gap-x-3 border-b border-edge/50 py-2 text-xs leading-5 last:border-b-0"
            >
              <span className="font-medium text-ink-3">{row.dim}</span>
              <span className="text-ink-2">{row.computer}</span>
              <span className="text-ink-2">{row.link}</span>
            </div>
          ))}
        </div>
        {onJump && shortcuts.length > 0 && (
          <div className="flex flex-wrap items-center gap-1 px-1 pt-1.5">
            {shortcuts.map((s) => {
              const Icon = s.icon;
              return (
                <button key={s.target} type="button" onClick={() => onJump(s.target)} className={cn(KEY, "px-2.5 text-xs text-ink-2 hover:text-ink")}>
                  <Icon size={14} aria-hidden style={{ color: s.color }} />
                  <span>{s.label}</span>
                </button>
              );
            })}
          </div>
        )}
      </Block>
    </div>
  );
}

/** A handbook chapter or scenario page (g:<id>): lead summary, structured sections with titled
 *  points and hairline command/path callouts, direct settings shortcuts, and related/next links. */
export function GuideTopicPage({
  id,
  Head,
  onTopic,
  onJump,
  access,
}: {
  id: string;
  Head: (p: { name: ReactNode; figures?: ReactNode; keys?: ReactNode }) => ReactNode;
  onTopic?: (nextId: string) => void;
  onJump?: (tab: string) => void;
  access?: GuideAccess;
}) {
  const lang = useLang();
  const { topic, nextChapter, relatedChapter } = guideTopicById(lang, id);
  if (!topic) return null;

  const visibleActions = onJump ? (topic.actions ?? []).filter((a) => canOpenTarget(a.target, access)) : [];
  const follow = nextChapter ?? relatedChapter;
  const followLabel = nextChapter ? t("guide.nextChapter") : t("guide.relatedChapter");

  return (
    <div className="flex flex-1 flex-col">
      <Head name={topic.title} figures={topic.tag} />

      <p className="m-0 px-2.5 pt-0.5 pb-2.5 text-sm leading-6 text-ink select-text">{topic.lead}</p>

      {topic.sections.map((sec) => (
        <Block key={sec.title} title={sec.title}>
          <div className="flex flex-col gap-3 px-2.5 py-1 select-text">
            {sec.text?.map((p) => (
              <p key={p} className="m-0 text-sm leading-6 text-ink-2">
                {p}
              </p>
            ))}
            {sec.points && (
              <div className="flex flex-col gap-3">
                {sec.points.map((pt) => (
                  <div key={pt.title} className="flex flex-col gap-0.5">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="text-sm font-medium text-ink">{pt.title}</span>
                      {pt.tag && <code className="g-tag rounded-sm px-1.5 font-mono text-[11px] leading-4.5 text-ink-3">{pt.tag}</code>}
                    </div>
                    <p className="m-0 text-sm leading-[21px] text-ink-2">{pt.detail}</p>
                  </div>
                ))}
              </div>
            )}
            {sec.callouts && (
              <div className="flex flex-col gap-2 py-0.5 pl-3 shadow-[inset_1px_0_0_var(--edge)]">
                {sec.callouts.map((c) => (
                  <div key={c.code} className="flex flex-col gap-0.5">
                    <code className="font-mono text-xs leading-5 break-all text-ink">{c.code}</code>
                    <span className="text-xs leading-5 text-ink-3">{c.note}</span>
                  </div>
                ))}
              </div>
            )}
          </div>
        </Block>
      ))}

      {(visibleActions.length > 0 || (follow && onTopic)) && (
        <Block>
          {visibleActions.map((a) => (
            <Field key={a.target + a.label} label={a.label} onClick={() => onJump!(a.target)}>
              {""}
            </Field>
          ))}
          {follow && onTopic && (
            <Field label={followLabel} onClick={() => onTopic(follow.id)}>
              <span className="truncate">{follow.title}</span>
            </Field>
          )}
        </Block>
      )}
    </div>
  );
}
