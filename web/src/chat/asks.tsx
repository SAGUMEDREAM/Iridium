// The confirmation panel (plan "确认面板"): one card per open ask, above the composer, and the
// confirmations agents' ir asked a panel for from this session (invites, tokens). A title, one line
// of summary, a main and a second key; the details open under it. An approval: the tool and its
// arguments (commands in monospace), allow / deny / always allow this session. A plan: its
// Markdown, approve or keep planning. A question: its options as keys, or your own words. Every
// answer goes to the ask's card (POST /v1/internal/button), as an app's does.
import { ClipboardList, MessageCircleQuestionMark, ShieldQuestion } from "lucide-react";
import { useState } from "react";
import { api } from "../api/client";
import type { Ask, CardAnswer, Need, Needs } from "../api/types.gen";
import { CardFrame } from "../card";
import { ConfirmCard } from "../confirms";
import { SecretHere } from "../secret";
import { useSecret } from "../secrets";
import { t } from "../i18n";
import { errText, toast } from "../toast";
import { cn } from "../ui";
import { useHostAccess } from "../data";
import { useCarried } from "../store";
import { Decide as DecideCard, ICON_SMALL, Question as QuestionCard, titleOf as cardTitle, type Reply } from "./askcard";
import { kindOf, toolLabel } from "./fold";
import { Markdown } from "./markdown";

/** Answering session's asks: the one being answered (busy), the one going away (leaving). */
function useAnswer(session: string, toasts = true) {
  const [busy, setBusy] = useState<string | null>(null);
  const [leaving, setLeaving] = useState<string | null>(null);
  const answer = async (a: Ask, r: Reply) => {
    setBusy(a.requestId);
    try {
      await api.answer(session, { card: a.card.id, ...r } satisfies CardAnswer);
      setLeaving(a.requestId);
      setTimeout(() => setLeaving(null), 140);
      if (toasts && a.kind === "permission") toast(r.option === "deny" ? t("toast.denied") : t("toast.allowed"), { description: r.option === "always" ? t("ask.always") : undefined });
    } catch (e) {
      toast(t("err.answer"), { error: true, description: errText(e) });
    } finally {
      setBusy(null);
    }
  };
  return { busy, leaving, answer };
}

/** What an open ask shows, for a guest, in place of its keys (docs/api.md "身份"):
 *  undefined, its keys; "", none and no words (its needs not come yet: not taken for another's);
 *  else what it waits on. A guest answers the questions of turns it began alone, which are
 *  exactly its needs (the stream's "needs", as GET needs); a plan or a tool approval is a
 *  non-guest member's. */
export function useWait(a: Ask): string | undefined {
  const full = useHostAccess();
  const needs = useCarried<Needs>("needs");
  if (full) return undefined;
  if (a.kind !== "question") return t("ask.waitNonGuest");
  if (!needs) return "";
  return needs.pending.some((c) => c.id === a.card.id) ? undefined : t("ask.waitAsker");
}

/** An ask in the conversation, among its agent's words (kumo, 2026-11-27: in it, not over the
 *  composer; the head over its run says whose): open, its card, flat, keys and all; off: shown,
 *  not to be answered. No toast: the line it becomes says it. */
/** far: an ask of an agent of another Iridium (docs/link.md): a question is answered here by the
 *  one whose turn raised it (mine); the rest waits on that Iridium's own people. */
export function AskInline({ session, ask, cwd, off, far, bare }: { session: string; ask: Ask; cwd: string; off?: boolean; far?: { mine: boolean }; bare?: boolean }) {
  const { busy, answer } = useAnswer(session, false);
  const b = busy === ask.requestId;
  const own = useWait(ask);
  const wait = far ? (ask.kind !== "question" ? t("ask.waitFar") : far.mine ? undefined : t("ask.waitAsker")) : own;
  return (
    <div inert={off} role="alertdialog" aria-label={titleOf(ask)} className={cn("@container", !bare && "rounded-lg border border-edge p-2.5 pl-3", off && "opacity-60")}>
      {ask.kind === "question" ? <Question a={ask} busy={b} wait={wait} send={(r) => void answer(ask, r)} /> : <Decide a={ask} cwd={cwd} busy={b} wait={wait} send={(r) => void answer(ask, r)} />}
    </div>
  );
}

/** An ask's message in a channel: open while its message carries the live ask (message.list's
 *  _data.ask, there only till it is answered or its turn is over), its card; else what it asked
 *  and how it went, the same past line for everyone (who answered what, or that none did). */
export function AskLine({ session, m, cwd, off, far }: { session: string; m: { ask?: Ask; asked?: Parameters<typeof AskDone>[0]["asked"]; answer?: Parameters<typeof AskDone>[0]["answer"]; text: string }; cwd: string; off?: boolean; far?: { mine: boolean } }) {
  return m.ask ? <AskInline session={session} ask={m.ask} cwd={cwd} off={off} far={far} /> : <AskDone asked={m.asked} answer={m.answer} text={m.text} />;
}

/** What an answer's option says done, by its id; "" for one that is its own words (a
 *  question's). */
function doneWord(option: string | undefined): string {
  switch (option) {
    case "allow":
      return t("ask.didAllow");
    case "deny":
      return t("ask.didDeny");
    case "always":
      return t("ask.didAlways");
    case "approve":
      return t("ask.didApprove");
    case "reject":
      return t("ask.didKeepPlanning");
  }
  return "";
}

/** An ask over, as a line among its agent's words: what it asked (its kind's icon and title, its
 *  command, path or reason), then how it went and who answered it (kumo, 2026-11-27), 已结束 for
 *  one no person answered. asked: what it asked as its message keeps it; text: its message's
 *  words, for one from before that was kept. */
export function AskDone({ asked, answer, text }: { asked?: { kind?: string; tool?: string; summary?: string }; answer?: { name?: string; option?: string; label?: string }; text: string }) {
  const lines = text.split("\n").map((l) => l.trim()).filter(Boolean);
  const a = { requestId: "", kind: asked?.kind ?? "permission", tool: asked?.tool ?? lines[0] ?? "" } as Ask;
  const summary = asked?.summary ?? lines[1] ?? "";
  const icon = a.kind === "plan" ? <ClipboardList size={14} /> : a.kind === "question" ? <MessageCircleQuestionMark size={14} /> : ICON_SMALL[kindOf(a.tool)] ?? <ShieldQuestion size={14} />;
  const word = answer ? doneWord(answer.option) || answer.label || "" : t("ask.over");
  const no = answer?.option === "deny" || answer?.option === "reject";
  return (
    <div className="flex h-7 min-w-0 items-center gap-1.5 text-sm text-ink-3 pointer-coarse:h-9">
      <span className="shrink-0">{icon}</span>
      <span className="shrink-0 text-ink-2">{a.kind === "permission" && a.tool ? toolLabel(a.tool) : titleOf(a)}</span>
      {summary && <span className={cn("min-w-0 flex-1 truncate", a.kind === "permission" && "font-mono text-[length:calc(13px*var(--s))]")}>{summary}</span>}
      {!summary && <span className="flex-1" />}
      <span className={cn("shrink-0 pl-2 text-xs", no ? "text-err" : "text-ink-3")}>{word}</span>
      {answer?.name && <span className="max-w-32 shrink-0 truncate text-xs text-ink-4">{answer.name}</span>}
    </div>
  );
}

export function Asks({ session, asks, cwd, confirms = [] }: { session: string; asks: Ask[]; cwd: string; confirms?: Need[] }) {
  const { busy, leaving, answer } = useAnswer(session);
  const secretHere = useSecret()?.at === session;
  if (!asks.length && !confirms.length && !secretHere) return null;
  return (
    // Padded out under negative margins: the cards' shadows (12px down, 32px blur) are not cut, nor
    // over the meters row under it. Whole, however long (the user, 2026-11-06): it scrolls only
    // where it would go past the top bar.
    <div className="no-bar -mx-8 -mt-3 mb-[-36px] flex max-h-[calc(100dvh-10rem)] flex-col gap-2 overflow-y-auto overscroll-contain px-8 pt-3 pb-11">
      <SecretHere at={session} />
      {confirms.map((c) => (
        <ConfirmCard key={c.id} c={c} at={session} />
      ))}
      {asks.map((a) => (
        <CardFrame key={a.requestId} leaving={leaving === a.requestId} label={titleOf(a)}>
          <AskBody a={a} cwd={cwd} busy={busy === a.requestId} send={(r) => void answer(a, r)} />
        </CardFrame>
      ))}
    </div>
  );
}

/** An ask's card inside its frame, its keys, or what it waits on (useWait). */
function AskBody({ a, cwd, busy, send }: { a: Ask; cwd: string; busy: boolean; send: (r: Reply) => void }) {
  const wait = useWait(a);
  return a.kind === "question" ? <Question a={a} busy={busy} wait={wait} send={send} /> : <Decide a={a} cwd={cwd} busy={busy} wait={wait} send={send} />;
}

/** An ask's title, in the page's words. */
const titleOf = (a: Ask) => cardTitle(a, t);

/** A plan's Markdown, as the page draws it. */
const drawPlan = (text: string) => <Markdown text={text} className="text-base" />;

function Decide(p: Omit<Parameters<typeof DecideCard>[0], "say" | "plan">) {
  return <DecideCard {...p} say={t} plan={drawPlan} />;
}

function Question(p: Omit<Parameters<typeof QuestionCard>[0], "say">) {
  return <QuestionCard {...p} say={t} />;
}
