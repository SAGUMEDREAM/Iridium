import { useQueryClient } from "@tanstack/react-query";
import { ChevronRight, X } from "lucide-react";
import { useMemo, useState, type FormEvent } from "react";
import { api } from "./api/client";
import { useQuery } from "./api/query";
import type { NamePoolEntry } from "./api/types.gen";
import { Marked } from "./colors";
import { useMe } from "./data";
import { t, useLang } from "./i18n";
import { namePoolQ } from "./namepoolopen";
import { openChat } from "./route";
import { Unfold } from "./rows";
import { errText, toast } from "./toast";
import { agentName, fine, Logo } from "./ui";

function scopeOf(scopes?: string[]): string {
  return scopes?.length ? scopes.join(", ") : "";
}

export function NamePoolBoard({
  close,
  adding = false,
  setAdding,
}: {
  close?: () => void;
  adding?: boolean;
  setAdding?: (v: boolean) => void;
}) {
  useLang();
  const qc = useQueryClient();
  const canEdit = !!useMe().data?.admin;
  const q = useQuery(namePoolQ);
  const [namesText, setNamesText] = useState("");
  const [scopeText, setScopeText] = useState("");
  const [busy, setBusy] = useState(false);

  const { active, free } = useMemo(() => {
    const a: NamePoolEntry[] = [];
    const f: NamePoolEntry[] = [];
    for (const e of q.data?.entries ?? []) {
      (e.active ? a : f).push(e);
    }
    a.sort((x, y) => x.name.localeCompare(y.name));
    f.sort((x, y) => x.name.localeCompare(y.name));
    return { active: a, free: f };
  }, [q.data?.entries]);

  const onAdd = async (ev?: FormEvent) => {
    ev?.preventDefault();
    const names = namesText
      .replace(/[,，、\n\r\t]+/g, " ")
      .trim()
      .split(/\s+/)
      .filter(Boolean);
    if (!names.length || busy) return;
    const scopes = scopeText
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    setBusy(true);
    try {
      const res = await api.addNamePool({ names, ...(scopes.length ? { scopes } : {}) });
      toast(t("names.added", { added: res.added, updated: res.updated }));
      setNamesText("");
      setScopeText("");
      setAdding?.(false);
      await qc.invalidateQueries({ queryKey: namePoolQ.queryKey });
    } catch (e) {
      toast(errText(e));
    } finally {
      setBusy(false);
    }
  };

  const onRemove = async (name: string) => {
    if (busy) return;
    setBusy(true);
    try {
      await api.removeNamePool([name]);
      toast(t("names.removed", { name }));
      await qc.invalidateQueries({ queryKey: namePoolQ.queryKey });
    } catch (e) {
      toast(errText(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col">
      <Unfold open={canEdit && adding}>
        <form onSubmit={(e) => void onAdd(e)} className="flex flex-col gap-2 px-2.5 pt-1 pb-2">
          <textarea
            rows={2}
            autoFocus={fine()}
            value={namesText}
            onChange={(e) => setNamesText(e.target.value)}
            onKeyDown={(e) => {
              if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
                e.preventDefault();
                void onAdd();
              }
            }}
            placeholder={t("names.namesPlaceholder")}
            className="no-ring w-full resize-none rounded-md g-field px-2.5 py-2 text-sm text-ink placeholder:text-ink-3"
          />
          <div className="flex items-center gap-2">
            <input
              type="text"
              value={scopeText}
              onChange={(e) => setScopeText(e.target.value)}
              placeholder={t("names.scopePlaceholder")}
              className="no-ring h-8 min-w-0 flex-1 rounded-md g-field px-2.5 text-xs text-ink placeholder:text-ink-3"
            />
            <button
              type="submit"
              disabled={busy || !namesText.trim()}
              className="g-press h-8 shrink-0 rounded-md bg-ink px-3 text-xs font-medium text-on-ink disabled:opacity-40"
            >
              {t("names.add")}
            </button>
          </div>
        </form>
      </Unfold>

      {!active.length && !free.length && !q.isPending ? (
        <p className="py-10 text-center text-sm text-ink-3">{t("names.empty")}</p>
      ) : (
        <>
          {active.length > 0 && (
            <section className="flex flex-col py-2">
              <span className="px-2.5 pb-1 text-[11px] font-medium leading-4 text-ink-3">{t("names.active")}</span>
              <div className="flex flex-col">
                {active.map((e) => {
                  const scope = scopeOf(e.scopes);
                  const meta = e.model || (e.agent ? agentName(e.agent) : "");
                  return (
                    <div
                      key={e.name}
                      className="group relative flex min-h-10 items-center rounded-md hover:g-picked-row pointer-coarse:min-h-11"
                    >
                      <button
                        type="button"
                        onClick={() => {
                          if (e.session) {
                            openChat(e.session);
                            close?.();
                          }
                        }}
                        className="g-press flex min-h-10 min-w-0 flex-1 items-center gap-2.5 px-2.5 text-left focus-visible:outline-2 focus-visible:outline-offset-[-2px] pointer-coarse:min-h-11"
                      >
                        {e.agent && <Logo agent={e.agent} size={16} className="shrink-0" />}
                        <Marked color={e.color} className="shrink-0 text-sm font-medium text-ink">
                          {e.name}
                        </Marked>
                        {scope && <span className="shrink-0 font-mono text-[11px] text-ink-4">{scope}</span>}
                        <span className="min-w-0 flex-1 truncate text-right text-xs text-ink-3">{meta}</span>
                        <ChevronRight size={15} className="shrink-0 text-ink-4" aria-hidden />
                      </button>
                      {canEdit && (
                        <button
                          type="button"
                          disabled={busy}
                          aria-label={t("names.remove", { name: e.name })}
                          onClick={() => void onRemove(e.name)}
                          className="g-press mr-1 grid size-7 shrink-0 place-items-center rounded-md text-ink-4 opacity-0 transition-opacity duration-(--dur-1) hover:text-err focus-visible:opacity-100 focus-visible:outline-2 group-hover:opacity-100 group-focus-within:opacity-100 pointer-coarse:size-9 pointer-coarse:opacity-100"
                        >
                          <X size={13} />
                        </button>
                      )}
                    </div>
                  );
                })}
              </div>
            </section>
          )}

          {free.length > 0 && (
            <section className="flex flex-col py-2">
              <span className="px-2.5 pb-1.5 text-[11px] font-medium leading-4 text-ink-3">{t("names.free")}</span>
              <div className="flex flex-wrap gap-x-1 gap-y-1 px-1">
                {free.map((e) => {
                  const scope = scopeOf(e.scopes);
                  return (
                    <span
                      key={e.name}
                      className="group inline-flex h-8 items-center gap-1 rounded-md pl-2.5 pr-1 text-sm text-ink-2 transition-colors duration-(--dur-1) hover:g-picked hover:text-ink focus-within:g-picked focus-within:text-ink pointer-coarse:h-9"
                    >
                      <span>{e.name}</span>
                      {scope && <span className="font-mono text-[11px] text-ink-4">{scope}</span>}
                      {canEdit && (
                        <button
                          type="button"
                          disabled={busy}
                          aria-label={t("names.remove", { name: e.name })}
                          onClick={() => void onRemove(e.name)}
                          className="g-press grid size-5 place-items-center rounded text-ink-4 opacity-0 transition-opacity duration-(--dur-1) hover:text-err focus-visible:opacity-100 focus-visible:outline-2 group-hover:opacity-100 group-focus-within:opacity-100 pointer-coarse:size-6 pointer-coarse:opacity-100"
                        >
                          <X size={12} />
                        </button>
                      )}
                    </span>
                  );
                })}
              </div>
            </section>
          )}
        </>
      )}
    </div>
  );
}
