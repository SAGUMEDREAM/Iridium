// A name's saved colour and scope stay on the card when its current session leaves.
import { Menu } from "@base-ui/react/menu";
import { useQueryClient } from "@tanstack/react-query";
import { ArrowUpRight, Layers, Pencil, Plus } from "lucide-react";
import { useMemo, useRef, useState, type RefObject } from "react";
import { api } from "./api/client";
import type { NamePool, NamePoolEntry, NamePoolGroup, NamePoolItem } from "./api/types.gen";
import { MainKey } from "./card";
import { validNick } from "./chat/channel/lib";
import { showRecord } from "./chat/recordopen";
import { Choose } from "./choose";
import { ColorDots, colorName, colorVar } from "./colors";
import { t } from "./i18n";
import { namePoolQ } from "./namepoolopen";
import { CardStrip, LIFT, LIFT_KEY, Line, NewCard, Page, PAPER, slot, stack, stripTitle } from "./roledeck";
import { showRole } from "./rolesopen";
import { SureFoot } from "./rows";
import { isPreset, parseHex } from "./tagcolor";
import { errText, toast } from "./toast";
import { agentName, cn, fine, Logo, MENU_ITEM, MenuPortal } from "./ui";
import { recordID } from "./who";

const groupName = (name = "") => name || t("names.default");
const modes = () => [
  { value: "auto", label: t("names.auto") },
  { value: "pick", label: t("names.pick") },
  { value: "off", label: t("names.off") },
];
const rules = () => [
  { value: "unique", label: t("names.unique") },
  { value: "suffix", label: t("names.suffix") },
];
type BoardProps = { pool?: NamePool; node?: string; readOnly?: boolean };

function Face({ entry, small, big }: { entry: NamePoolEntry; small?: boolean; big?: boolean }) {
  const c = entry.activeColor || entry.color;
  const tint = c ? colorVar(c) : "var(--ink-4)";
  const scope = entry.scopes?.join(", ") || t("names.universal");
  const detail = entry.active ? entry.role || entry.model || groupName(entry.group) : c ? colorName(c) : t("names.automatic");
  return (
    <>
      <span
        aria-hidden
        className={cn("absolute inset-x-0 top-0", small ? "h-[35%]" : "h-[42%]")}
        style={{ background: `color-mix(in srgb, ${tint} ${c ? 26 : 15}%, var(--paper))` }}
      />
      <span
        className={cn(
          "role-face relative mb-auto grid shrink-0 place-items-center rounded-face bg-paper font-semibold shadow-[0_0_0_0.5px_var(--edge)]",
          big ? "size-20 text-3xl" : small ? "size-10 text-lg" : "size-14 text-2xl",
        )}
      >
        {entry.agent ? (
          <Logo agent={entry.agent} size={small ? 22 : big ? 42 : 30} />
        ) : (
          <span style={{ color: `color-mix(in srgb, ${tint} 65%, var(--ink))` }}>{[...entry.name][0]?.toUpperCase()}</span>
        )}
        {entry.active && <span className="absolute right-0 bottom-0 size-2.5 rounded-full bg-run ring-2 ring-paper" aria-label={t("names.active")} />}
      </span>
      <span className={cn("relative truncate font-semibold", big ? "text-xl" : small ? "text-[13.5px]" : "text-[15px]")}>{entry.name}</span>
      <span className={cn("relative mt-0.5 truncate text-ink-2", big ? "text-sm" : small ? "text-[11px]" : "text-xs")}>{entry.agent ? agentName(entry.agent) : scope}</span>
      <span className={cn("relative mt-0.5 flex items-center gap-1.5 text-ink-3", big ? "text-sm" : small ? "text-[11px]" : "text-xs")}>
        {c && <span className="size-2 shrink-0 rounded-full ring-1 ring-edge" style={{ background: tint }} />}
        <span className="truncate">{detail}</span>
      </span>
    </>
  );
}

function GroupHeading({ group, readOnly, node }: Pick<BoardProps, "node" | "readOnly"> & { group: NamePoolGroup }) {
  const qc = useQueryClient();
  const [busy, setBusy] = useState(false);
  const change = async (patch: Partial<NamePoolGroup>) => {
    setBusy(true);
    try {
      const data = await api.setNamePoolGroup({ name: group.name, ...patch }, node);
      qc.setQueryData(namePoolQ(node).queryKey, data);
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    } finally {
      setBusy(false);
    }
  };
  const label = groupName(group.name);
  const cls = "h-8 pr-0.5 pl-1.5 text-xs font-normal text-ink-3";
  return (
    <div className="role-run sticky left-0 flex h-10 w-max items-center gap-0.5 whitespace-nowrap text-sm font-medium">
      {readOnly ? (
        <span className="mr-1 max-w-36 truncate">{label}</span>
      ) : (
        <button
          type="button"
          className="g-press flex h-8 items-center gap-1 rounded-md pr-1 hover:g-picked"
          aria-label={t("names.editGroup", { name: label })}
          onClick={() => showRole("pool:group:" + group.name)}
        >
          <span className="max-w-28 truncate">{label}</span>
          <Pencil size={11} className="text-ink-4" />
        </button>
      )}
      {readOnly ? (
        <span className="text-xs font-normal text-ink-3">
          {modes().find((o) => o.value === group.mode)?.label} {rules().find((o) => o.value === group.duplicate)?.label}
        </span>
      ) : (
        <>
          <Choose className={cls} label={label + " " + t("names.mode")} disabled={busy} value={group.mode ?? "auto"} options={modes()} onChange={(mode) => void change({ mode })} />
          <Choose
            className={cls}
            label={label + " " + t("names.duplicate")}
            disabled={busy}
            value={group.duplicate ?? "unique"}
            options={rules()}
            onChange={(duplicate) => void change({ duplicate })}
          />
        </>
      )}
    </div>
  );
}

export function NamePoolStrip({
  pool,
  node,
  readOnly,
  small,
  left,
  error,
  retry,
}: BoardProps & {
  small: boolean;
  left: RefObject<number>;
  error: unknown;
  retry: () => void;
}) {
  const strip = useRef<HTMLDivElement>(null);
  const runs = useMemo(() => {
    const active: NamePoolEntry[] = [];
    const grouped = new Map<string, NamePoolEntry[]>();
    for (const e of pool?.entries ?? []) {
      if (e.active) active.push(e);
      else {
        const name = e.group ?? "";
        if (!grouped.has(name)) grouped.set(name, []);
        grouped.get(name)!.push(e);
      }
    }
    const list: { group?: NamePoolGroup; entries: NamePoolEntry[] }[] = [];
    if (active.length) list.push({ entries: active });
    for (const group of pool?.groups ?? []) list.push({ group, entries: grouped.get(group.name) ?? [] });
    return list;
  }, [pool]);
  const jump = (i: number) => {
    const el = strip.current?.children[i];
    el?.scrollIntoView({ block: "nearest", inline: "start", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth" });
  };
  return (
    <section className="shrink-0">
      <h3 className={stripTitle}>
        {t("names.pool")}
        {pool && <span className="text-xs font-normal text-ink-3 tabular-nums">{pool.total}</span>}
        {pool && (
          <Menu.Root>
            <Menu.Trigger
              aria-label={t("names.jump")}
              title={t("names.jump")}
              className="g-press grid size-8 place-items-center rounded-md text-ink-3 hover:g-picked data-popup-open:g-picked"
            >
              <Layers size={15} />
            </Menu.Trigger>
            <MenuPortal>
              <Menu.Positioner sideOffset={4} collisionPadding={8} className="z-50">
                <Menu.Popup className="g-unfold glass thick float no-bar max-h-(--available-height) min-w-40 overflow-y-auto rounded-lg p-1.5 text-ink outline-none">
                  {runs.map(({ group }, i) => (
                    <Menu.Item key={group ? "g:" + group.name : "active"} className={MENU_ITEM} onClick={() => jump(i)}>
                      {group ? groupName(group.name) : t("names.active")}
                    </Menu.Item>
                  ))}
                  {!readOnly && (
                    <Menu.Item className={MENU_ITEM} onClick={() => showRole("pool:new")}>
                      <Plus size={14} />
                      {t("names.newGroup")}
                    </Menu.Item>
                  )}
                </Menu.Popup>
              </Menu.Positioner>
            </MenuPortal>
          </Menu.Root>
        )}
      </h3>
      {!pool ? (
        <div className="flex h-(--card-h) items-center justify-center gap-2 text-sm text-ink-3">
          {error ? (
            <button className="g-press" onClick={retry}>
              {t("msg.retry")}
            </button>
          ) : (
            t("msg.loading")
          )}
        </div>
      ) : (
        <CardStrip target={strip} label={t("names.pool")} left={left}>
          {runs.map(({ group, entries }) => (
            <section
              key={group ? "g:" + group.name : "active"}
              aria-label={group ? groupName(group.name) : t("names.active")}
              className={cn("shrink-0 snap-start transition-opacity duration-(--dur-2)", group?.mode === "off" && "opacity-45 hover:opacity-75 focus-within:opacity-100")}
            >
              {group ? (
                <GroupHeading group={group} readOnly={readOnly} node={node} />
              ) : (
                <div className="role-run sticky left-0 flex h-10 w-max items-center gap-2 text-sm font-medium">
                  <span className="size-2 rounded-full bg-run" />
                  {t("names.active")}
                </div>
              )}
              <div className={stack}>
                {entries.map((e) => (
                  <button
                    type="button"
                    key={e.name}
                    aria-label={e.name}
                    title={e.name}
                    onClick={() => showRole("pool:entry:" + e.name)}
                    className={cn(LIFT, LIFT_KEY, slot, "role-card", small ? "p-2.5" : "p-3.5", "pr-[calc(var(--over)+6px)]")}
                  >
                    <Face entry={e} small={small} />
                  </button>
                ))}
                {group && !readOnly && <NewCard label={t("names.newName")} small={small} onClick={() => showRole("pool:add:" + group.name)} />}
                {group && readOnly && !entries.length && <span className="text-sm text-ink-3">{t("names.empty")}</span>}
              </div>
            </section>
          ))}
          {!readOnly && (
            <div className="role-final shrink-0 pt-10">
              <NewCard label={t("names.newGroup")} small={small} onClick={() => showRole("pool:new")} />
            </div>
          )}
        </CardStrip>
      )}
    </section>
  );
}

// Keep commas and spaces inside rgb(...), including when multiple items share a line.
export function parseNames(raw: string) {
  const entries: NamePoolItem[] = [];
  const invalid: string[] = [];
  for (const item of raw.match(/(?:rgb\([^)]*\)|[^\s,，、])+/gi) ?? []) {
    const colon = item.indexOf(":");
    const name = colon < 0 ? item : item.slice(0, colon);
    const text = item.slice(colon + 1).toLowerCase();
    const c = text === "auto" ? "" : isPreset(text) ? text : parseHex(text);
    if (!validNick(name) || (colon >= 0 && c === undefined)) invalid.push(item);
    else entries.push(colon < 0 ? { name } : { name, color: c });
  }
  return { entries, invalid };
}

const field = "g-field min-h-10 w-full min-w-0 rounded-lg px-3 py-2 text-[15px] placeholder:text-ink-3 focus-visible:outline-2";

function GroupEditor({ pool, node, group }: { pool: NamePool; node?: string; group?: NamePoolGroup }) {
  const qc = useQueryClient();
  const [name, setName] = useState(group?.name || "");
  const [mode, setMode] = useState(group?.mode ?? "auto");
  const [duplicate, setDuplicate] = useState(group?.duplicate ?? "unique");
  const [busy, setBusy] = useState(false);
  const title = group ? groupName(group.name) : t("names.newGroup");
  const exists = !group && !!name.trim() && (name.trim() === "默认" || pool.groups.some((g) => g.name === name.trim()));
  const submit = async (remove: boolean) => {
    if (busy || exists || (!group && !name.trim())) return;
    setBusy(true);
    try {
      const updated = remove ? await api.removeNamePoolGroup(name, node) : await api.setNamePoolGroup({ name: name.trim(), mode, duplicate }, node);
      qc.setQueryData(namePoolQ(node).queryKey, updated);
      showRole("");
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
      setBusy(false);
    }
  };
  return (
    <Page
      card={
        <div className={cn(PAPER, "items-center justify-center gap-4 px-4 text-ink-3")}>
          <Layers size={42} strokeWidth={1.4} />
          <span className="max-w-full truncate text-xl font-semibold text-ink">{name.trim() || title}</span>
        </div>
      }
      head={<h2 className="mb-4 truncate text-xl font-semibold">{title}</h2>}
    >
      {!group && (
        <Line label={t("names.groupName")}>
          <input
            className={field}
            aria-label={t("names.groupName")}
            autoFocus={fine()}
            value={name}
            aria-invalid={exists}
            onChange={(e) => setName(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.nativeEvent.isComposing) void submit(false);
            }}
          />
        </Line>
      )}
      {exists && (
        <p role="alert" className="text-right text-sm text-err">
          {t("names.duplicateGroup")}
        </p>
      )}
      <Line label={t("names.mode")}>
        <Choose value={mode} label={t("names.mode")} options={modes()} onChange={setMode} />
      </Line>
      <Line label={t("names.duplicate")}>
        <Choose value={duplicate} label={t("names.duplicate")} options={rules()} onChange={setDuplicate} />
      </Line>
      <div className="mt-5 flex items-center justify-end gap-3">
        {group && (
          <button className="g-press rounded-lg px-3 py-2 text-sm hover:g-picked" onClick={() => showRole("pool:add:" + group.name)}>
            {t("names.newName")}
          </button>
        )}
        <MainKey busy={busy} disabled={exists || (!group && !name.trim())} onClick={() => void submit(false)}>
          {group ? t("manage.save") : t("role.create")}
        </MainKey>
      </div>
      {!!group?.name && <SureFoot label={t("names.removeGroup")} sure={t("names.confirmGroup")} run={() => void submit(true)} />}
    </Page>
  );
}

function EntryEditor({ pool, node, readOnly, entry, group }: BoardProps & { pool: NamePool; entry?: NamePoolEntry; group: string }) {
  const qc = useQueryClient();
  const [raw, setRaw] = useState(entry?.name ?? "");
  const [target, setTarget] = useState(group);
  const [scope, setScope] = useState(entry?.scopes?.join(", ") ?? "");
  const [color, setColor] = useState<string | undefined>(entry?.color);
  const [busy, setBusy] = useState(false);
  const [rejected, setRejected] = useState<string[]>([]);
  const { entries, invalid } = useMemo(() => parseNames(raw), [raw]);
  const errors = [...invalid, ...rejected];
  const title = entry?.name ?? t("names.newName");
  const scopes = scope.split(/[,，、\s]+/).filter(Boolean);
  const preview: NamePoolEntry = { ...entry, name: entries[0]?.name || title, group: target, color: entries[0]?.color ?? color, scopes, activeColor: undefined };
  const submit = async (remove: boolean) => {
    if (busy || (!remove && (!entries.length || errors.length))) return;
    setBusy(true);
    try {
      if (entry && remove) {
        await api.removeNamePool([entry.name], node);
        toast(t("names.removed", { name: entry.name }));
      } else {
        const result = await api.addNamePool({ group: target, color, entries, scopes: scopes.length ? scopes : entry ? ["*"] : undefined }, node);
        if (result.invalid?.length) {
          setRejected(result.invalid);
          setRaw(result.invalid.join(" "));
          setBusy(false);
        }
        toast(t("names.added", { added: result.added, updated: result.updated }));
        await qc.invalidateQueries({ queryKey: namePoolQ(node).queryKey });
        if (result.invalid?.length) return;
      }
      if (remove) await qc.invalidateQueries({ queryKey: namePoolQ(node).queryKey });
      showRole("");
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
      setBusy(false);
    }
  };
  return (
    <Page
      card={
        <div className={cn(PAPER, "p-5")}>
          <Face entry={preview} big />
        </div>
      }
      head={<h2 className="mb-3 truncate text-xl font-semibold">{title}</h2>}
    >
      {!entry && (
        <label className="flex flex-col gap-2 pb-2 text-[15px]">
          {t("names.one")}
          <textarea
            autoFocus={fine()}
            className={cn(field, "no-bar h-24 resize-none")}
            value={raw}
            spellCheck={false}
            aria-invalid={!!errors.length}
            placeholder={t("names.batch")}
            onChange={(e) => {
              setRaw(e.target.value);
              setRejected([]);
            }}
            onKeyDown={(e) => {
              if ((e.ctrlKey || e.metaKey) && e.key === "Enter" && !e.nativeEvent.isComposing) void submit(false);
            }}
          />
        </label>
      )}
      {!!errors.length && (
        <p role="alert" className="text-sm break-words text-err">
          {t("names.invalid", { names: errors.join(", ") })}
        </p>
      )}
      <Line label={t("names.group")}>
        {readOnly ? (
          groupName(target)
        ) : (
          <Choose label={t("names.group")} value={target} options={pool.groups.map((g) => ({ value: g.name, label: groupName(g.name) }))} onChange={setTarget} />
        )}
      </Line>
      <Line label={t("role.colour")}>{readOnly ? color ? colorName(color) : t("names.automatic") : <ColorDots value={color} onChange={setColor} />}</Line>
      <Line label={t("names.scope")}>
        {readOnly ? (
          scope || t("names.universal")
        ) : (
          <input aria-label={t("names.scope")} className={field} value={scope} onChange={(e) => setScope(e.target.value)} placeholder={t("names.scopePlaceholder")} />
        )}
      </Line>
      {entry?.session && (
        <button
          type="button"
          className="g-press mt-3 flex h-9 items-center gap-2 self-start rounded-md px-2 text-sm text-ink-2 hover:g-picked"
          onClick={() => showRecord(recordID(entry.session!, node), entry.name)}
        >
          {t("names.session")}
          <ArrowUpRight size={15} />
        </button>
      )}
      {!readOnly && (
        <div className="mt-4 flex items-end justify-end gap-3">
          {entry && <SureFoot label={t("names.remove", { name: entry.name })} sure={t("role.deleteSure")} run={() => void submit(true)} />}
          <MainKey busy={busy} disabled={!entries.length || !!errors.length} onClick={() => void submit(false)}>
            {entry ? t("manage.save") : t("names.add")}
          </MainKey>
        </div>
      )}
    </Page>
  );
}

export function NamePoolEditor({ pool, node, readOnly, at }: BoardProps & { at: string }) {
  if (!pool) return null;
  const entry = at.startsWith("entry:") ? pool.entries.find((e) => e.name === at.slice(6)) : undefined;
  const group = at.startsWith("group:") ? pool.groups.find((g) => g.name === at.slice(6)) : undefined;
  if ((group || at === "new") && !readOnly) return <GroupEditor pool={pool} node={node} group={group} />;
  if (entry || (at.startsWith("add:") && !readOnly))
    return <EntryEditor pool={pool} entry={entry} node={node} readOnly={readOnly} group={entry?.group ?? (entry ? "" : at.slice(4))} />;
  return (
    <button type="button" className="g-press m-4 self-start" onClick={() => showRole("")}>
      {t("nav.back")}
    </button>
  );
}
