// Concept hint popovers (classic circle-exclamation trigger, hover + click) and Settings › 导览:
// its topics for a person (guidetopics.ts) and the agents' text.
import { Popover } from "@base-ui/react/popover";
import { ArrowRight, Check, CircleAlert, Copy } from "lucide-react";
import { useState, type ReactNode } from "react";
import aiGuide from "../../internal/irhelp/guide.md?raw";
import { t, useLang } from "./i18n";
import { guideTopics } from "./guidetopics";
import { Block, Field, KEY } from "./rows";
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

/** Settings › 导览 (kumo #318): a line a topic, each opening its own page (GuideTopicPage), and
 *  the agents' text (internal/irhelp/guide.md, the same as ir api help guide) on one of its own. */
export function GuidePage({ Head, onOpen }: { Head: (p: { name: ReactNode; figures?: ReactNode; keys?: ReactNode }) => ReactNode; onOpen: (x: string) => void }) {
  const lang = useLang();
  const topics = guideTopics(lang);
  return (
    <div className="flex flex-1 flex-col">
      <Head name={t("guide.title")} keys={<CopyAi />} />
      <Block>
        {topics.map((x) => (
          <Field key={x.id} label={x.title} onClick={() => onOpen("g:" + x.id)}>
            {""}
          </Field>
        ))}
      </Block>
      <Block>
        <Field label={t("guide.tabAi")} onClick={() => onOpen("g:ai")}>
          {""}
        </Field>
      </Block>
    </div>
  );
}

/** The key that copies the agents' text, for pasting to an agent elsewhere. */
function CopyAi() {
  const [copied, setCopied] = useState(false);
  const copy = () =>
    void navigator.clipboard.writeText(aiGuide.trim()).then(() => {
      setCopied(true);
      toast(t("guide.copiedAi"));
      setTimeout(() => setCopied(false), 1800);
    });
  return (
    <button type="button" onClick={copy} className={KEY}>
      {copied ? <Check size={14} aria-hidden /> : <Copy size={14} aria-hidden />}
      {t("guide.copyAi")}
    </button>
  );
}

/** A topic's page (g:<id>): its parts, each a block, its words plain; "ai": the agents' text. */
export function GuideTopicPage({ id, Head }: { id: string; Head: (p: { name: ReactNode; figures?: ReactNode; keys?: ReactNode }) => ReactNode }) {
  const lang = useLang();
  if (id === "ai")
    return (
      <div className="flex flex-1 flex-col">
        <Head name={t("guide.tabAi")} keys={<CopyAi />} />
        <Block>
          <pre className="no-bar m-0 overflow-x-auto px-2.5 py-1 font-mono text-xs leading-6 whitespace-pre-wrap text-ink-2 shadow-[inset_1px_0_0_var(--edge)] select-text">{aiGuide.trim()}</pre>
        </Block>
      </div>
    );
  const topic = guideTopics(lang).find((x) => x.id === id);
  if (!topic) return null;
  return (
    <div className="flex flex-1 flex-col">
      <Head name={topic.title} />
      {topic.sections.map((sec) => (
        <Block key={sec.title} title={sec.title}>
          <div className="flex flex-col gap-2 px-2.5 py-1 text-sm leading-6 text-ink-2 select-text">
            {sec.text?.map((p) => (
              <p key={p} className="m-0">
                {p}
              </p>
            ))}
            {sec.items && (
              <ul className="m-0 flex list-disc flex-col gap-1.5 pl-4.5 marker:text-ink-4">
                {sec.items.map((p) => (
                  <li key={p}>{p}</li>
                ))}
              </ul>
            )}
          </div>
        </Block>
      ))}
    </div>
  );
}
