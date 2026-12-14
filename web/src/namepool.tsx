// A name's saved colour and scope stay on the card when its current session leaves.
import { useQueryClient } from "@tanstack/react-query";
import { ArrowUpRight, Layers, Pencil, Plus } from "lucide-react";
import { useMemo, useState, type RefObject } from "react";
import { api } from "./api/client";
import type { NamePool, NamePoolEntry, NamePoolGroup, NamePoolItem } from "./api/types.gen";
import { MainKey } from "./card";
import { validNick } from "./chat/channel/lib";
import { showRecord } from "./chat/recordopen";
import { Choose } from "./choose";
import { ColorDots, colorName, colorVar } from "./colors";
import { t } from "./i18n";
import { namePoolQ } from "./namepoolopen";
import { CardStrip, DeckHeading, LIFT, LIFT_KEY, Line, NewCard, Page, PAPER, slot, stack, usePortrait } from "./roledeck";
import { showRole } from "./rolesopen";
import { SureFoot } from "./rows";
import { isPreset, parseHex } from "./tagcolor";
import { errText, toast } from "./toast";
import { agentName, cn, fine, IconKey, Logo, Switch } from "./ui";
import { recordID } from "./who";

const groupName = (name = "") => name || t("names.default");
const modes = () => [
  { value: "auto", label: t("names.auto") },
  { value: "pick", label: t("names.pick") },
  { value: "off", label: t("names.off") },
];
type BoardProps = { pool?: NamePool; node?: string; readOnly?: boolean; select: (key: string) => void };
type CreateHere = (at: string) => void;

function Face({ entry, small, big, mode }: { entry: NamePoolEntry; small?: boolean; big?: boolean; mode?: string }) {
  const c = entry.activeColor || entry.color;
  const tint = c ? colorVar(c) : "var(--ink-4)";
  const scope = entry.scopes?.join(", ") || t("names.universal");
  const state = mode === "off" ? t("names.off") : mode === "pick" || entry.random === false ? t("names.pick") : t("names.auto");
  const detail = entry.active ? entry.role || entry.model || groupName(entry.group) : state;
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
        {entry.avatar ? (
          <img src={entry.avatar} loading="lazy" alt="" className="size-full rounded-face object-cover" />
        ) : entry.agent ? (
          <Logo agent={entry.agent} size={small ? 22 : big ? 42 : 30} />
        ) : (
          <span style={{ color: `color-mix(in srgb, ${tint} 65%, var(--ink))` }}>{[...entry.name][0]?.toUpperCase()}</span>
        )}
        {entry.active && <span className="absolute right-0 bottom-0 size-2.5 rounded-full bg-run ring-2 ring-paper" aria-label={t("names.active")} />}
      </span>
      <span className={cn("relative truncate font-semibold", big ? "text-xl" : small ? "text-[13.5px]" : "text-[15px]")}>{entry.name}</span>
      <span className={cn("relative mt-0.5 truncate text-ink-2", big ? "text-sm" : small ? "text-[11px]" : "text-xs")}>
        {entry.agent ? (
          <span className="flex items-center gap-1">
            <Logo agent={entry.agent} size={12} />
            {agentName(entry.agent)}
          </span>
        ) : (
          entry.group || (entry.scopes?.length ? scope : groupName())
        )}
      </span>
      <span className={cn("relative mt-0.5 flex items-center gap-1.5 text-ink-3", big ? "text-sm" : small ? "text-[11px]" : "text-xs")}>
        {c && <span className="size-2 shrink-0 rounded-full ring-1 ring-edge" style={{ background: tint }} />}
        <span className="truncate">{detail}</span>
      </span>
    </>
  );
}

export function NamePoolStrip({
  pool,
  readOnly,
  small,
  left,
  error,
  retry,
  category,
  select,
  createHere,
}: BoardProps & {
  small: boolean;
  left: RefObject<number>;
  error: unknown;
  retry: () => void;
  category: string;
  createHere?: CreateHere;
}) {
  const groups = pool?.groups ?? [];
  const active = groups.find((g) => "group:" + g.name === category);
  const key = active || category === "active" ? category : "all";
  const entries = useMemo(() => (pool?.entries ?? []).filter((e) => key === "all" || (key === "active" ? e.active : (e.group ?? "") === active?.name)), [pool, key, active]);
  const modes = new Map(groups.map((g) => [g.name, g.mode]));
  const filters = [
    { key: "all", label: t("names.all") },
    { key: "active", label: t("names.active"), icon: <span className="size-1.5 rounded-full bg-run" /> },
    ...groups.map((g) => ({ key: "group:" + g.name, label: groupName(g.name) })),
  ];
  const make = readOnly ? createHere && (() => createHere("pool:add:")) : pool ? () => showRole("pool:add:" + (active?.name ?? "")) : undefined;
  return (
    <section className="shrink-0">
      <DeckHeading
        label={t("names.pool")}
        count={entries.length}
        filters={filters}
        value={key}
        onChange={select}
        actions={
          !readOnly &&
          pool && (
            <div className="flex shrink-0 items-center">
              {active && (
                <IconKey label={t("names.editGroup", { name: groupName(active.name) })} onClick={() => showRole("pool:group:" + active.name)} className="size-8">
                  <Pencil size={14} />
                </IconKey>
              )}
              <button
                type="button"
                aria-label={t("names.newGroup")}
                title={t("names.newGroup")}
                onClick={() => showRole("pool:new")}
                className="g-press flex h-8 items-center gap-1 whitespace-nowrap rounded-lg px-1.5 text-xs text-ink-2 hover:g-picked"
              >
                <Plus size={15} />
                {t("names.group")}
              </button>
            </div>
          )
        }
      />
      {error && !pool ? (
        <button className="g-press m-4" onClick={retry}>
          {t("msg.retry")}
        </button>
      ) : (
        <CardStrip key={key} label={t("names.pool")} left={left}>
          <NewCard label={readOnly ? (createHere ? t("role.localCreate") : t("role.locked")) : t("names.newName")} small={small} onClick={make} />
          <div className={stack}>
            {entries.map((e) => (
              <button
                key={e.name}
                type="button"
                aria-label={e.name}
                title={e.name}
                onClick={() => showRole("pool:entry:" + e.name)}
                className={cn(LIFT, LIFT_KEY, slot, "role-card", small ? "p-2.5" : "p-3.5", "pr-[calc(var(--over)+6px)]", modes.get(e.group ?? "") === "off" && "opacity-55")}
              >
                <Face entry={e} small={small} mode={modes.get(e.group ?? "")} />
              </button>
            ))}
          </div>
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

function GroupEditor({ pool, node, group, select }: BoardProps & { pool: NamePool; group?: NamePoolGroup }) {
  const qc = useQueryClient();
  const [name, setName] = useState(group?.name || "");
  const [mode, setMode] = useState(group?.mode ?? "auto");
  const fixed = group?.name === "";
  const [busy, setBusy] = useState(false);
  const title = group ? groupName(group.name) : t("names.newGroup");
  const exists = !fixed && !!name.trim() && (name.trim() === "默认" || pool.groups.some((g) => g.name !== group?.name && g.name === name.trim()));
  const invalid = exists || (!fixed && !name.trim());
  const submit = async (remove: boolean) => {
    if (busy || (!remove && invalid)) return;
    setBusy(true);
    try {
      const updated = remove
        ? await api.removeNamePoolGroup(group!.name, node)
        : await api.setNamePoolGroup({ name: name.trim(), mode, ...(group?.name && group.name !== name.trim() ? { previousName: group.name } : {}) }, node);
      qc.setQueryData(namePoolQ(node).queryKey, updated);
      select(remove ? "all" : "group:" + name.trim());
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
      {!fixed && (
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
      <div className="mt-5 flex items-center justify-end gap-3">
        {group && (
          <button className="g-press rounded-lg px-3 py-2 text-sm hover:g-picked" onClick={() => showRole("pool:add:" + group.name)}>
            {t("names.newName")}
          </button>
        )}
        <MainKey busy={busy} disabled={invalid} onClick={() => void submit(false)}>
          {group ? t("manage.save") : t("role.create")}
        </MainKey>
      </div>
      {!!group?.name && <SureFoot label={t("names.removeGroup")} sure={t("names.confirmGroup")} run={() => void submit(true)} />}
    </Page>
  );
}

function EntryEditor({ pool, node, readOnly, entry, group, select }: BoardProps & { pool: NamePool; entry?: NamePoolEntry; group: string }) {
  const qc = useQueryClient();
  const [raw, setRaw] = useState(entry?.name ?? "");
  const [target, setTarget] = useState(group);
  const [scope, setScope] = useState(entry?.scopes?.join(", ") ?? "");
  const [color, setColor] = useState<string | undefined>(entry?.color);
  const [busy, setBusy] = useState(false);
  const [rejected, setRejected] = useState<string[]>([]);
  const [avatar, setAvatar] = useState<string>();
  const portrait = usePortrait(avatar ?? entry?.avatar, <span>{[...raw][0] || "+"}</span>, setAvatar);
  const [random, setRandom] = useState<boolean | undefined>(entry?.random);
  const mode = pool.groups.find((g) => g.name === target)?.mode ?? "auto";
  const { entries, invalid } = useMemo(
    () =>
      entry
        ? {
            entries: validNick(raw.trim()) ? [{ name: raw.trim(), previousName: entry.name } as NamePoolItem] : [],
            invalid: raw.trim() && !validNick(raw.trim()) ? [raw.trim()] : [],
          }
        : parseNames(raw),
    [raw, entry],
  );
  const conflict = !!entry && pool.entries.some((e) => e.name !== entry.name && e.name.toLowerCase() === raw.trim().toLowerCase());
  const errors = [...invalid, ...rejected];
  const title = entry?.name ?? t("names.newName");
  const scopes = scope.split(/[,，、\s]+/).filter(Boolean);
  const preview: NamePoolEntry = {
    ...entry,
    avatar: avatar ?? entry?.avatar,
    random: random ?? true,
    name: entries[0]?.name || title,
    group: target,
    color: entries[0]?.color ?? color,
    scopes,
    activeColor: undefined,
  };
  const submit = async (remove: boolean) => {
    if (busy || (!remove && (!entries.length || errors.length || conflict || portrait.pending))) return;
    setBusy(true);
    try {
      if (entry && remove) {
        await api.removeNamePool([entry.name], node);
        toast(t("names.removed", { name: entry.name }));
      } else {
        const result = await api.addNamePool({ group: target, color, avatar, random, entries, scopes: scopes.length ? scopes : entry ? ["*"] : undefined }, node);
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
      else if (!entry || (entry.group ?? "") !== target) select("group:" + target);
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
          <Face entry={preview} mode={mode} big />
        </div>
      }
      head={<h2 className="mb-3 truncate text-xl font-semibold">{title}</h2>}
    >
      {entry && !readOnly && (
        <Line label={t("names.one")}>
          <input
            className={field}
            aria-label={t("names.one")}
            value={raw}
            maxLength={32}
            aria-invalid={!!errors.length || conflict}
            onChange={(e) => {
              setRaw(e.target.value);
              setRejected([]);
            }}
          />
        </Line>
      )}
      {conflict && (
        <span role="alert" className="text-sm text-err">
          {t("names.conflict")}
        </span>
      )}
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
      {readOnly
        ? entry?.avatar && (
            <Line label={t("profile.avatar")}>
              <img src={entry.avatar} alt="" className="size-8 rounded-face" />
            </Line>
          )
        : portrait.editor}
      <Line label={t("names.random")}>
        {mode !== "auto" ? (
          <span className="text-sm text-ink-3">{mode === "off" ? t("names.off") : t("names.pick")}</span>
        ) : (
          <Switch label={t("names.random")} on={random ?? true} disabled={readOnly} onChange={setRandom} />
        )}
      </Line>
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
          <MainKey busy={busy} disabled={!entries.length || !!errors.length || conflict || portrait.pending} onClick={() => void submit(false)}>
            {entry ? t("manage.save") : t("names.add")}
          </MainKey>
        </div>
      )}
    </Page>
  );
}

export function NamePoolEditor({ pool, node, readOnly, at, select }: BoardProps & { at: string }) {
  if (!pool) return <button type="button" className="g-press m-4 self-start" onClick={() => showRole("")}>{t("nav.back")}</button>;
  const entry = at.startsWith("entry:") ? pool.entries.find((e) => e.name === at.slice(6)) : undefined;
  const group = at.startsWith("group:") ? pool.groups.find((g) => g.name === at.slice(6)) : undefined;
  if ((group || at === "new") && !readOnly) return <GroupEditor select={select} pool={pool} node={node} group={group} />;
  if (entry || (at.startsWith("add:") && !readOnly))
    return <EntryEditor select={select} pool={pool} entry={entry} node={node} readOnly={readOnly} group={entry?.group ?? (entry ? "" : at.slice(4))} />;
  return (
    <button type="button" className="g-press m-4 self-start" onClick={() => showRole("")}>
      {t("nav.back")}
    </button>
  );
}
