// Quick-action buttons (<button type="send|secret">) and wait/handoff status footer
// (<at ... wait="..."/>) attached directly below an agent's reply.
import { useQueryClient } from "@tanstack/react-query";
import { Check, CornerDownRight, LoaderCircle, LockKeyhole } from "lucide-react";
import { useState } from "react";
import { api, type ReplyButton, type WaitNote, type WaitWho } from "../../api/client";
import type { Color } from "../../api/types.gen";
import { COLORS, Marked, useAgentColor } from "../../colors";
import { secretsQ, useMe } from "../../data";
import { t } from "../../i18n";
import { clearChannelNeed, optimisticClearNeed } from "../../pending";
import { useListRow } from "../../store";
import { errText, toast } from "../../toast";
import { cn, needForMe, Tip } from "../../ui";
import { who } from "../../who";
import { MemberFace } from "./face";
import type { AgentRow } from "./lib";

const isColor = (c?: string): c is Color => !!c && (COLORS as readonly string[]).includes(c);

function WaitTargetTag({ target, agents }: { target: WaitWho; agents: AgentRow[] }) {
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
        <MemberFace
          member={target.id}
          name={label}
          agent={matched?.agent}
          node={matched?.node ?? parsed?.node}
          avatar={target.avatar}
          size={14}
        />
      )}
      {isAgentTarget && color ? (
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
  wait,
  buttons,
  active,
  may,
  agents,
}: {
  channel: string;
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

  const list = buttons ?? [];
  if (!wait && !list.length) return null;

  const viewer = me.data?.id;
  const targets = wait?.targets ?? [];
  const hasPersonTarget = targets.length === 0 || targets.some((x) => x.kind !== "agent");
  const waitActive = !!wait && active && !!row?.needs && hasPersonTarget;
  const forMe =
    waitActive &&
    (needForMe(row, viewer) ||
      (!!viewer && targets.some((x) => x.kind !== "agent" && x.id === viewer)));

  const sendReply = async (idx: number, b: ReplyButton) => {
    if (!may || !active || sendingIdx !== null || sentIdx !== null) return;
    const text = (b.text || b.label).trim();
    if (!text) return;
    setSendingIdx(idx);
    try {
      const go = () => api.send(channel, text);
      await (row?.needs ? optimisticClearNeed(channel, go) : go());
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
      const notice = t("reply.secretStored", { name });
      const go = () => api.send(channel, notice);
      await (row?.needs ? optimisticClearNeed(channel, go) : go());
    } catch (e) {
      toast(t("err.secret"), { error: true, description: errText(e) });
    } finally {
      setSavingSecret(false);
    }
  };

  const openBtn = openSecret !== null ? list[openSecret] : undefined;

  return (
    <div className="mt-2 flex flex-col gap-1.5" data-reply-actions="">
      {list.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5">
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
                    "g-press inline-flex items-center gap-1.5 rounded-lg border px-2.5 text-xs transition-colors duration-(--dur-1) outline-none focus-visible:ring-2 focus-visible:ring-ink/25",
                    enabled
                      ? cn(
                          "h-8 border-edge bg-paper font-medium text-ink hover:g-picked pointer-coarse:h-9",
                          isOpen && "border-ink/40 g-picked",
                        )
                      : "h-7 border-edge/60 bg-transparent text-ink-3 opacity-60",
                  )}
                >
                  {done ? (
                    <Check size={12} className="shrink-0 text-ink-3" aria-hidden />
                  ) : (
                    <LockKeyhole size={12} className="shrink-0 text-ink-3" aria-hidden />
                  )}
                  <span>{done ? `${b.label} · ${t("reply.secretDone")}` : b.label}</span>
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
                  "g-press inline-flex items-center gap-1.5 rounded-lg border px-2.5 text-xs transition-colors duration-(--dur-1) outline-none focus-visible:ring-2 focus-visible:ring-ink/25",
                  enabled
                    ? "h-8 border-edge bg-paper font-medium text-ink hover:g-picked pointer-coarse:h-9"
                    : cn(
                        "h-7 border-edge/60 bg-transparent text-ink-3",
                        picked ? "border-ink/30 text-ink-2 opacity-85" : "opacity-55",
                      ),
                )}
              >
                {busy && <LoaderCircle size={12} className="shrink-0 animate-spin" aria-hidden />}
                {picked && <Check size={12} className="shrink-0" aria-hidden />}
                <span>{b.label}</span>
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
          className="g-fade flex max-w-md flex-col gap-1.5 rounded-lg border border-edge bg-paper p-2.5"
        >
          <div className="flex items-center gap-1.5 text-xs">
            <LockKeyhole size={12} className="shrink-0 text-ink-3" aria-hidden />
            <code className="font-mono font-medium text-ink">{openBtn.name}</code>
            {openBtn.note && <span className="min-w-0 truncate text-ink-3">· {openBtn.note}</span>}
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
              className="g-field h-8 min-w-0 flex-1 rounded-md px-2.5 text-sm outline-none pointer-coarse:h-9"
            />
            <button
              type="button"
              onClick={() => {
                setOpenSecret(null);
                setSecretVal("");
              }}
              className="g-press h-8 shrink-0 rounded-md px-2.5 text-xs text-ink-2 hover:g-picked pointer-coarse:h-9"
            >
              {t("reply.secretCancel")}
            </button>
            <button
              type="submit"
              disabled={savingSecret || !secretVal.trim()}
              className="g-press inline-flex h-8 shrink-0 items-center gap-1 rounded-md bg-ink px-3 text-xs font-medium text-on-ink disabled:opacity-45 pointer-coarse:h-9"
            >
              {savingSecret && <LoaderCircle size={12} className="animate-spin" aria-hidden />}
              {t("reply.secretSave")}
            </button>
          </div>
          <span className="text-[11px] text-ink-3">{t("reply.secretHint")}</span>
        </form>
      )}

      {wait && (
        <div
          data-wait-footer=""
          className={cn(
            "flex min-w-0 items-center gap-1.5 text-xs leading-snug",
            forMe ? "text-need" : "text-ink-3",
          )}
        >
          <CornerDownRight
            size={12}
            className={cn("shrink-0", forMe ? "text-need" : "text-ink-4")}
            aria-hidden
          />
          {forMe ? (
            <>
              <span className="size-1.5 shrink-0 rounded-full bg-need" aria-hidden />
              <span className="shrink-0 font-medium">{t("reply.you")}</span>
            </>
          ) : targets.length > 0 ? (
            <span className="inline-flex min-w-0 shrink-0 items-center gap-1">
              {targets.slice(0, 3).map((wt, i) => (
                <span key={`${wt.id ?? wt.name}-${i}`} className="inline-flex min-w-0 items-center gap-1">
                  {i > 0 && <span className="text-ink-4">、</span>}
                  <WaitTargetTag target={wt} agents={agents} />
                </span>
              ))}
            </span>
          ) : null}
          {(forMe || targets.length > 0) && (
            <span className={cn("shrink-0", forMe ? "text-need/50" : "text-ink-4")}>·</span>
          )}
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
                className="g-press group/done -my-1 ml-0.5 grid size-6 shrink-0 place-items-center rounded-full outline-none focus-visible:ring-2 focus-visible:ring-ink/25 pointer-coarse:size-7"
              >
                <span
                  className={cn(
                    "grid size-4 place-items-center rounded-full border-[1.25px] transition-colors duration-(--dur-1)",
                    forMe
                      ? "border-need/60 text-need group-hover/done:border-need group-hover/done:bg-need group-hover/done:text-paper"
                      : "border-ink-4/70 text-ink-3 group-hover/done:border-ink-2 group-hover/done:bg-ink-2 group-hover/done:text-paper",
                  )}
                >
                  <Check size={10} strokeWidth={2.75} aria-hidden />
                </span>
              </button>
            </Tip>
          )}
        </div>
      )}
    </div>
  );
}
