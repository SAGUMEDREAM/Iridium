// The names an agent may be given (ir utils names): the built-in ones and the ones added here. On
// the roles' page (roleboard.tsx) one line says how many (NamesKey); pressed, its page lists them
// all (NamesEditor): to add more, or take an added one away.
import { useQueryClient } from "@tanstack/react-query";
import { ArrowUpRight, ChevronRight, Plus, X } from "lucide-react";
import { useState } from "react";
import { api } from "./api/client";
import type { NamePool } from "./api/types.gen";
import { MainKey } from "./card";
import { showRecord } from "./chat/recordopen";
import { validNick } from "./chat/channel/lib";
import { t } from "./i18n";
import { namePoolQ } from "./namepoolopen";
import { Page } from "./roledeck";
import { showRole } from "./rolesopen";
import { errText, toast } from "./toast";
import { cn, IconKey, Logo } from "./ui";
import { Marked } from "./marked";
import { recordID } from "./who";

/** How many: built in, added, free (none known yet: —). */
const counts = (pool?: NamePool) => {
  const builtin = pool?.entries.filter((e) => e.builtin).length;
  return { builtin, added: pool && pool.entries.length - builtin!, free: pool?.free };
};
const shown = (n?: number) => (n === undefined ? "—" : String(n));

/** The line under the cards: 名称池, how many are built in, added, free; pressed, its page. */
export function NamesKey({ pool }: { pool?: NamePool }) {
  const n = counts(pool);
  return (
    <div className="shrink-0 px-4 @[520px]:px-6">
      <button
        type="button"
        onClick={() => showRole("names")}
        className="g-press flex h-11 w-full items-center gap-4 rounded-lg px-3 text-[14px] outline-none hover:g-picked focus-visible:ring-2 focus-visible:ring-ink/30"
      >
        <span className="shrink-0 font-semibold">{t("names.pool")}</span>
        <span className="no-bar flex min-w-0 flex-1 items-center justify-end gap-3 overflow-x-auto whitespace-nowrap text-ink-3 tabular-nums">
          <span>{`${t("names.builtin")} ${shown(n.builtin)}`}</span>
          <span>{`${t("names.custom")} ${shown(n.added)}`}</span>
          <span>{`${t("names.free")} ${shown(n.free)}`}</span>
        </span>
        <ChevronRight size={15} className="shrink-0 text-ink-4" />
      </button>
    </div>
  );
}

/** The names' page (docs/前端设计规范.md "名称库纯纸面排版"): every name as plain text, in two
 *  groups: 在用 (a row each: its agent's mark, the name under its colour's highlighter, the model, a
 *  key to its session) and 可用 (flowing, no frames; an added one shows × to take it away as it is
 *  pointed at, focused or on touch; a card's reserved name in faint ink, its card named). The head's
 *  right end, 添加, unfolds the field to add more (spaces or commas between). */
export function NamesEditor({ pool, node, readOnly }: { pool?: NamePool; node?: string; readOnly?: boolean }) {
  const qc = useQueryClient();
  const [adding, setAdding] = useState(false);
  const [raw, setRaw] = useState("");
  // The names the server would not take, kept in the field.
  const [refused, setRefused] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const entries = pool?.entries ?? [];
  const active = entries.filter((e) => e.active);
  const free = entries.filter((e) => !e.active);
  const typed = raw.split(/[\s,，、]+/).filter(Boolean);
  const invalid = [...new Set([...typed.filter((x) => !validNick(x)), ...refused])];
  const fresh = () => qc.invalidateQueries({ queryKey: namePoolQ(node).queryKey });
  const add = async () => {
    if (busy || !typed.length || invalid.length) return;
    setBusy(true);
    try {
      const r = await api.addNamePool({ names: typed }, node);
      setRaw(r.invalid?.join(" ") ?? "");
      setRefused(r.invalid ?? []);
      await fresh();
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    } finally {
      setBusy(false);
    }
  };
  const remove = async (name: string) => {
    try {
      await api.removeNamePool([name], node);
      await fresh();
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    }
  };
  const section = (label: string, n: number) => (
    <div className="flex min-h-12 items-center gap-2 pt-2 text-[15px] font-semibold">
      {label}
      <span className="text-xs font-normal text-ink-3 tabular-nums">{n}</span>
    </div>
  );
  return (
    <Page head={null}>
      <div className="flex items-center gap-3 pb-2">
        <h2 className="m-0 min-w-0 flex-1 truncate text-[22px] font-semibold tracking-[0.005em]">{t("names.pool")}</h2>
        {!readOnly && (
          <button type="button" aria-expanded={adding} onClick={() => setAdding((v) => !v)} className="g-press flex h-8 shrink-0 items-center gap-1 rounded-lg px-2 text-[14px] outline-none hover:g-picked focus-visible:ring-2 focus-visible:ring-ink/30">
            <Plus size={15} />
            {t("names.add")}
          </button>
        )}
      </div>
      {adding && !readOnly && (
        <div className="g-unfold pb-2">
          <div className="flex items-center gap-2">
            <input
              autoFocus
              aria-label={t("names.add")}
              aria-invalid={!!invalid.length}
              value={raw}
              spellCheck={false}
              placeholder={t("names.namesPlaceholder")}
              onChange={(e) => (setRaw(e.target.value), setRefused([]))}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.nativeEvent.isComposing) void add();
              }}
              className={cn("g-field min-h-10 w-full min-w-0 flex-1 rounded-lg px-3 py-2 text-[15px] placeholder:text-ink-3 focus-visible:outline-2", invalid.length > 0 && "text-err")}
            />
            <MainKey busy={busy} disabled={!typed.length || !!invalid.length} onClick={() => void add()} className="h-10">
              {t("names.add")}
            </MainKey>
          </div>
          {!!invalid.length && (
            <p role="alert" className="m-0 pt-2 text-sm break-words text-err">
              {t("names.invalid", { names: invalid.join(", ") })}
            </p>
          )}
        </div>
      )}
      {section(t("names.active"), active.length)}
      {active.map((e) => (
        <div key={e.name} className="flex min-h-10 items-center gap-3 text-[15px]">
          {e.agent && <Logo agent={e.agent} size={16} className="shrink-0" />}
          <Marked color={e.activeColor}>{e.name}</Marked>
          <span className="min-w-0 flex-1 truncate text-xs text-ink-3">{e.model}</span>
          {e.session && (
            <IconKey label={t("names.session")} onClick={() => showRecord(recordID(e.session!, node), e.name)}>
              <ArrowUpRight size={15} />
            </IconKey>
          )}
        </div>
      ))}
      {section(t("names.free"), free.length)}
      <div className="flex flex-wrap gap-x-4 gap-y-1.5 pb-4 text-[15px]">
        {free.map((e) => (
          <span key={e.name} className={cn("group inline-flex items-center gap-0.5", e.reserved && "text-ink-3")} title={e.reserved ? t("names.reserved", { name: e.reserved }) : undefined}>
            {e.name}
            {!e.builtin && !readOnly && (
              <button
                type="button"
                aria-label={t("names.remove", { name: e.name })}
                onClick={() => void remove(e.name)}
                className="g-press grid size-5 place-items-center rounded-full text-ink-3 opacity-0 outline-none group-hover:opacity-100 hover:text-ink focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-ink/30 [@media(hover:none)]:opacity-100"
              >
                <X size={12} />
              </button>
            )}
          </span>
        ))}
      </div>
    </Page>
  );
}
