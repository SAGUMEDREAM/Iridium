// Quick-action buttons (<button type="send|secret">) and wait/handoff status footer
// (<at ... wait="..."/>) attached directly below an agent's reply. Handed to an agent (its to,
// docs/channels.md "唤醒"): one line "→ face name" each, nothing for a person to press or tick;
// greyed, the name struck, 未唤醒, where it was not woken.
import { useQueryClient } from "@tanstack/react-query";
import { ArrowRight, Check, CornerDownRight, LoaderCircle, LockKeyhole } from "lucide-react";
import { useState } from "react";
import { api, type ReplyButton, type WaitNote, type WaitWho } from "../../api/client";
import type { ChannelMembers, Color } from "../../api/types.gen";
import { Marked, useAgentColor } from "../../colors";
import { secretsQ, useMe } from "../../data";
import { t } from "../../i18n";
import { clearChannelNeed, optimisticClearNeed } from "../../pending";
import { useListRow } from "../../store";
import { isColor } from "../../tagcolor";
import { errText, toast } from "../../toast";
import { cn, needForMe, Tip } from "../../ui";
import { who } from "../../who";
import { MemberFace } from "./face";
import { nickSpans, type AgentRow } from "./lib";
import { fromOf, wakesFor } from "./scripts";

function WaitTargetTag({ target, agents, asleep }: { target: WaitWho; agents: AgentRow[]; asleep?: boolean }) {
  const isAgentTarget = target.kind === "agent";
  const matched = isAgentTarget && target.id ? agents.find((a) => a.member === target.id) : undefined;
  const parsed = target.id ? who(target.id) : undefined;
  const liveColor = useAgentColor(
    isAgentTarget && target.id
      ? {
          session: matched?.session ?? parsed?.session ?? "",
          member: target.id,
          ...(matched?.node ? { node: matched.node } : parsed?.node ? { node: parsed.node } : {}),
        }
      : undefined,
  );
  const color: Color | undefined = liveColor ?? (isColor(target.color) ? target.color : undefined);
  const label = matched?.nick || target.name;
  return (
    <span className="inline-flex min-w-0 items-center gap-1">
      {target.id && (
        <span className={cn("inline-flex shrink-0", asleep && "opacity-45")}>
          <MemberFace
            member={target.id}
            name={label}
            agent={matched?.agent}
            node={matched?.node ?? parsed?.node}
            avatar={target.avatar}
            size={14}
          />
        </span>
      )}
      {asleep ? (
        <span className="truncate font-medium text-ink-4 line-through">{label}</span>
      ) : isAgentTarget && color ? (
        <Marked color={color} className="truncate font-medium">
          {label}
        </Marked>
      ) : (
        <span className="truncate font-medium text-ink-2">{label}</span>
      )}
    </span>
  );
}

export function ReplyActions({
  channel,
  author,
  wait,
  buttons,
  active,
  may,
  agents,
}: {
  channel: string;
  author: string;
  wait?: WaitNote;
  buttons?: ReplyButton[];
  active: boolean;
  may: boolean;
  agents: AgentRow[];
}) {
  const qc = useQueryClient();
  const me = useMe();
  const row = useListRow(channel);
  const [sentIdx, setSentIdx] = useState<number | null>(null);
  const [sendingIdx, setSendingIdx] = useState<number | null>(null);
  const [openSecret, setOpenSecret] = useState<number | null>(null);
  const [secretVal, setSecretVal] = useState("");
  const [savingSecret, setSavingSecret] = useState(false);
  const [storedSecrets, setStoredSecrets] = useState<Record<number, boolean>>({});

  const targets = wait?.targets ?? [];
  const toAgents = targets.filter((x) => x.kind === "agent");
  const people = targets.filter((x) => x.kind !== "agent");
  // Handed to agents alone: nothing here for a person to press.
  const hasPersonTarget = targets.length === 0 || people.length > 0;
  const list = hasPersonTarget ? (buttons ?? []) : [];
  // Working is shown only while it is the agent's latest word.
  if ((!wait || (wait.working && !active)) && !list.length) return null;

  const viewer = me.data?.id;
  const waitActive = !!wait && active && !!row?.needs && hasPersonTarget;
  // Who it waits on, faces and names as everyone sees them, the viewer's own too (kumo #473: its
  // face, not 你); none named, a need for the viewer: the viewer's.
  const shownPeople: WaitWho[] =
    people.length > 0
      ? people
      : waitActive && viewer && needForMe(row, viewer)
        ? [{ id: viewer, name: me.data?.name ?? "", avatar: me.data?.avatar, kind: "person" }]
        : [];

  // Read the current subscription at click time. A linked agent may have
  // no local session row, so address the button's author by full member ID.
  const post = async (text: string) => {
    const members = await qc.ensureQueryData<ChannelMembers>({ queryKey: ["members", channel], queryFn: () => api.members(channel) });
    const target = members.members.find((m) => m.member === author);
    const nick = target?.nick || target?.name;
    const mention = target && !wakesFor(fromOf(target.on ?? []), members.me ?? viewer) && !(nick && nickSpans(text, [nick]).length);
    const go = () => mention ? api.command(channel, author, text) : api.send(channel, text);
    await (row?.needs ? optimisticClearNeed(channel, go) : go());
  };

  const sendReply = async (idx: number, b: ReplyButton) => {
    if (!may || !active || sendingIdx !== null || sentIdx !== null) return;
    const text = (b.text || b.label).trim();
    if (!text) return;
    setSendingIdx(idx);
    try {
      await post(text);
      setSentIdx(idx);
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    } finally {
      setSendingIdx(null);
    }
  };

  const submitSecret = async (idx: number, b: ReplyButton) => {
    const name = b.name?.trim();
    const val = secretVal.trim();
    if (!may || !name || !val || savingSecret) return;
    setSavingSecret(true);
    try {
      await api.putSecret(name, { value: val, ...(b.note ? { note: b.note } : {}), session: channel });
      void qc.invalidateQueries({ queryKey: secretsQ.queryKey });
      toast(t("secrets.stored", { name }));
      setSecretVal("");
      setOpenSecret(null);
      setStoredSecrets((prev) => ({ ...prev, [idx]: true }));
      await post(t("reply.secretStored", { name }));
    } catch (e) {
      toast(t("err.secret"), { error: true, description: errText(e) });
    } finally {
      setSavingSecret(false);
    }
  };

  const openBtn = openSecret !== null ? list[openSecret] : undefined;

  return (
    <div className="mt-2.5 flex flex-col gap-2" data-reply-actions="">
      {list.length > 0 && (
        <div className="flex flex-col gap-1.5">
          {list.map((b, i) => {
            if (b.type === "secret") {
              const done = !!storedSecrets[i];
              const isOpen = openSecret === i;
              const enabled = may && active && !done;
              return (
                <button
                  key={`sec-${i}-${b.name ?? b.label}`}
                  type="button"
                  disabled={!enabled}
                  onClick={() => {
                    if (!enabled) return;
                    setSecretVal("");
                    setOpenSecret(isOpen ? null : i);
                  }}
                  className={cn(
                    "group/cb inline-flex w-fit max-w-full items-start gap-1.5 rounded-sm py-0.5 text-left text-sm leading-[1.55] transition-[color,opacity] duration-(--dur-1) outline-none focus-visible:ring-2 focus-visible:ring-ink/25 pointer-coarse:py-1",
                    enabled
                      ? "cursor-pointer text-ink"
                      : done
                        ? "cursor-default text-ink-2"
                        : "cursor-default text-ink-3 opacity-45",
                  )}
                >
                  {done ? (
                    <Check size={13} className="mt-[4px] shrink-0 text-ink-2" aria-hidden />
                  ) : (
                    <LockKeyhole
                      size={13}
                      className={cn(
                        "mt-[4px] shrink-0 transition-colors duration-(--dur-1)",
                        enabled ? "text-ink-4 group-hover/cb:text-ink-2" : "text-ink-4",
                      )}
                      aria-hidden
                    />
                  )}
                  <span
                    className={cn(
                      "min-w-0 break-words",
                      enabled &&
                        cn(
                          "underline decoration-1 underline-offset-[3.5px] transition-[text-decoration-color] duration-(--dur-1)",
                          isOpen ? "decoration-ink" : "decoration-ink-4 group-hover/cb:decoration-ink",
                        ),
                    )}
                  >
                    {done ? `${b.label} ${t("reply.secretDone")}` : b.label}
                  </span>
                </button>
              );
            }
            const busy = sendingIdx === i;
            const picked = sentIdx === i;
            const enabled = may && active && sentIdx === null && sendingIdx === null;
            const preview = b.text && b.text !== b.label ? b.text : undefined;
            const btn = (
              <button
                key={`send-${i}-${b.label}`}
                type="button"
                disabled={!enabled}
                onClick={() => void sendReply(i, b)}
                className={cn(
                  "group/cb inline-flex w-fit max-w-full items-start gap-1.5 rounded-sm py-0.5 text-left text-sm leading-[1.55] transition-[color,opacity] duration-(--dur-1) outline-none focus-visible:ring-2 focus-visible:ring-ink/25 pointer-coarse:py-1",
                  enabled
                    ? "cursor-pointer text-ink"
                    : picked
                      ? "cursor-default text-ink-2"
                      : "cursor-default text-ink-3 opacity-45",
                )}
              >
                {busy ? (
                  <LoaderCircle size={13} className="mt-[4px] shrink-0 animate-spin text-ink-3" aria-hidden />
                ) : picked ? (
                  <Check size={13} className="mt-[4px] shrink-0 text-ink-2" aria-hidden />
                ) : (
                  <CornerDownRight
                    size={13}
                    className={cn(
                      "mt-[4px] shrink-0 transition-[color,transform] duration-(--dur-1)",
                      enabled ? "text-ink-4 group-hover/cb:translate-x-[1.5px] group-hover/cb:text-ink-2" : "text-ink-4",
                    )}
                    aria-hidden
                  />
                )}
                <span
                  className={cn(
                    "min-w-0 break-words",
                    enabled &&
                      "underline decoration-ink-4 decoration-1 underline-offset-[3.5px] transition-[text-decoration-color] duration-(--dur-1) group-hover/cb:decoration-ink",
                  )}
                >
                  {b.label}
                </span>
              </button>
            );
            return preview ? (
              <Tip key={`send-${i}-${b.label}`} label={preview}>
                {btn}
              </Tip>
            ) : (
              btn
            );
          })}
        </div>
      )}

      {openSecret !== null && openBtn?.type === "secret" && openBtn.name && active && may && (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            void submitSecret(openSecret, openBtn);
          }}
          className="g-fade g-picked flex max-w-md flex-col gap-2 rounded-lg p-2.5"
        >
          <div className="flex items-center gap-1.5 text-xs">
            <LockKeyhole size={13} className="shrink-0 text-ink-3" aria-hidden />
            <code className="font-mono font-medium text-ink">{openBtn.name}</code>
            {openBtn.note && <span className="min-w-0 truncate text-ink-3">{openBtn.note}</span>}
          </div>
          <div className="flex items-center gap-1.5">
            <input
              type="password"
              autoFocus
              autoComplete="off"
              spellCheck={false}
              value={secretVal}
              onChange={(e) => setSecretVal(e.target.value)}
              placeholder={t("reply.secretPlaceholder")}
              aria-label={openBtn.name}
              className="no-ring h-8 min-w-0 flex-1 rounded-md bg-fill px-2.5 text-sm placeholder:text-ink-3 pointer-coarse:h-10"
            />
            <button
              type="button"
              onClick={() => {
                setOpenSecret(null);
                setSecretVal("");
              }}
              className="g-press h-8 shrink-0 rounded-md px-2.5 text-sm text-ink-2 hover:g-picked pointer-coarse:h-10"
            >
              {t("reply.secretCancel")}
            </button>
            <button
              type="submit"
              disabled={savingSecret || !secretVal.trim()}
              className="g-press inline-flex h-8 shrink-0 items-center gap-1.5 rounded-md bg-ink px-3 text-sm font-medium text-on-ink disabled:opacity-50 pointer-coarse:h-10"
            >
              {savingSecret && <LoaderCircle size={13} className="animate-spin" aria-hidden />}
              {t("reply.secretSave")}
            </button>
          </div>
          <span className="text-[11px] text-ink-3">{t("reply.secretHint")}</span>
        </form>
      )}

      {wait?.working && active && (
        <div data-working-footer="" className="flex min-w-0 items-center gap-1.5 text-xs leading-snug text-ink-3">
          <CornerDownRight size={12} className="shrink-0 text-ink-4" aria-hidden />
          <span className="min-w-0 truncate">{t("reply.working")}</span>
        </div>
      )}

      {wait && !wait.working && hasPersonTarget && (
        <div
          data-wait-footer=""
          className="group/wait flex min-w-0 items-center gap-1.5 text-xs leading-snug text-ink-3"
        >
          <CornerDownRight size={12} className="shrink-0 text-ink-4" aria-hidden />
          {shownPeople.length > 0 ? (
            <span className="inline-flex min-w-0 shrink-0 items-center gap-1">
              {shownPeople.slice(0, 3).map((wt, i) => (
                <span key={`${wt.id ?? wt.name}-${i}`} className="inline-flex min-w-0 items-center gap-1">
                  {i > 0 && <span className="text-ink-4">、</span>}
                  <WaitTargetTag target={wt} agents={agents} />
                </span>
              ))}
            </span>
          ) : null}
          <span className="min-w-0 truncate">{wait.text}</span>
          {waitActive && may && (
            <Tip label={t("menu.markDone")}>
              <button
                type="button"
                data-need-done=""
                aria-label={t("menu.markDone")}
                onClick={() =>
                  void clearChannelNeed(channel).catch((err) =>
                    toast(t("err.action"), { error: true, description: errText(err) }),
                  )
                }
                className="g-press -my-0.5 ml-0.5 inline-flex shrink-0 items-center gap-0.5 rounded px-1.5 py-0.5 text-[11px] text-ink-3 opacity-0 transition-[opacity,background-color,color] duration-(--dur-1) outline-none group-hover/wait:opacity-100 hover:bg-fill hover:text-ink focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-ink/25 pointer-coarse:opacity-100"
              >
                <Check size={10} strokeWidth={2.5} aria-hidden />
                <span>{t("reply.done")}</span>
              </button>
            </Tip>
          )}
        </div>
      )}
      {toAgents.map((wt, i) => {
        const asleep = wt.woken === false;
        return (
          <div
            key={`${wt.id ?? wt.name}-${i}`}
            data-to-agent=""
            data-asleep={asleep || undefined}
            className={cn("flex min-w-0 items-center gap-1.5 text-xs leading-snug", asleep ? "text-ink-4" : "text-ink-3")}
          >
            <ArrowRight size={12} className="shrink-0 text-ink-4" aria-hidden />
            <WaitTargetTag target={wt} agents={agents} asleep={asleep} />
            {asleep && <span className="shrink-0">{t("reply.notWoken")}</span>}
          </div>
        );
      })}
    </div>
  );
}
