import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useQuery } from "./api/query";
import { Menu } from "@base-ui/react/menu";
import { ChevronDown, Crown, Trash2 } from "lucide-react";
import { useState } from "react";
import { api } from "./api/client";
import type { Agent, Login, MachineGrant, ServerLink } from "./api/types.gen";
import { ofWeb } from "./apps";
import { isSeat } from "./chat/channel/setup";
import { personPattern, who } from "./who";
import { MainKey, SecondKey } from "./card";
import { useFolderColors } from "./colors";
import { isMaster, useApps, useMachines, useMe } from "./data";
import { AccessFields, grantOfTier, shownGroup, tierCaps, tierLabel } from "./guest";
import { useGuilds } from "./guilds";
import { t } from "./i18n";
import { AddItemRow, ItemRow, Seen } from "./itemrow";
import { Block, FIELD_LINE, Field, Unfold } from "./rows";
import { errText, toast } from "./toast";
import { AGENTS, Avatar, cn, MENU_ITEM, MenuPortal, SureKey, Switch } from "./ui";

const box = "g-field no-ring h-9 min-w-0 flex-1 rounded-md px-2 text-sm";

function useAccessWrite(machine: string) {
  const qc = useQueryClient();
  return useMutation({
    scope: { id: "machine:" + machine },
    mutationFn: async (op: () => Promise<unknown>) => {
      await op();
    },
    onSuccess: () => Promise.all([qc.invalidateQueries({ queryKey: ["apps"] }), qc.invalidateQueries({ queryKey: ["machineAccess", machine] })]),
    onError: (error) => toast(t("guest.failed"), { error: true, description: errText(error) }),
  });
}

type Choice = { id: string; name: string };

function LoginMenu({ label, choices, pick, value }: { label: string; choices: Choice[]; pick: (id: string) => void; value?: string }) {
  return (
    <Menu.Root>
      <Menu.Trigger aria-label={value ? label + " · " + value : label} className={cn(FIELD_LINE, "data-popup-open:g-picked-row", value === undefined ? "size-10 shrink-0 justify-center" : "w-full")}>
        {value ? (
          <span className="min-w-0 flex-1 py-1 text-sm break-words">{value}</span>
        ) : (
          value !== undefined && (
            <>
              <span className="min-w-0 max-w-[60%] truncate text-sm">{label}</span>
              <span className="min-w-0 flex-1 truncate text-right text-sm text-ink-3">{t("manage.none")}</span>
            </>
          )
        )}
        <ChevronDown size={15} aria-hidden="true" className="shrink-0 text-ink-3" />
      </Menu.Trigger>
      <MenuPortal>
        <Menu.Positioner side="bottom" align="end" sideOffset={4} collisionPadding={8} className="z-50">
          <Menu.Popup
            aria-label={label}
            className="g-unfold glass thick float no-bar max-h-[min(24rem,var(--available-height))] w-[min(17rem,var(--available-width))] overflow-y-auto rounded-lg p-1.5 text-ink outline-none"
          >
            {choices.map(({ id, name }) => (
              <Menu.Item key={id} nativeButton render={<button type="button" />} className={cn(MENU_ITEM, "w-full text-left")} onClick={() => pick(id)}>
                <span className="min-w-0 truncate">{name}</span>
              </Menu.Item>
            ))}
          </Menu.Popup>
        </Menu.Positioner>
      </MenuPortal>
    </Menu.Root>
  );
}

function isPersonLogin(node: string, id: string) {
  return !!id && !isSeat(id) && who(node + "/" + id).kind === "person" && !AGENTS.includes(id as Agent);
}

/** The provider appoints a login on the receiving node. It may not have spoken here yet. */
export function MachineMaster({ machine, node, current, name, candidates, clear }: { clear?: () => void; machine: string; node: string; current?: string; name?: string; candidates: Login[] }) {
  const [open, setOpen] = useState(false);
  const [input, setInput] = useState("");
  const choices = candidates.filter((l) => node + "/" + l.id !== current && isPersonLogin(node, l.id));
  const save = useAccessWrite(machine);
  const login = input.trim();
  const who = login.includes("/") ? login : node + "/" + login;
  const valid = login && who !== current && who.startsWith(node + "/") && isPersonLogin(node, who.slice(node.length + 1));
  return (
    <>
      <div className="flex items-center gap-2">
        <div className="flex min-w-0 flex-1 flex-col">
          <Field label={clear ? t("manage.owner") : t("access.owner")} open={open} onClick={() => setOpen(!open)}>
            <span className="truncate">{name || candidates.find((l) => node + "/" + l.id === current)?.name || current || t("manage.none")}</span>
          </Field>
        </div>
        {clear && <SecondKey onClick={clear}>{t("apps.notMine")}</SecondKey>}
      </div>
      <Unfold open={open}>
        <div className="flex items-center gap-2 px-2 py-1">
          <input
            className={box}
            aria-label={t("machines.login")}
            placeholder={t("machines.login")}
            value={input}
            onChange={(e) => setInput(e.target.value)}
            autoCapitalize="none"
            autoCorrect="off"
            autoComplete="off"
            spellCheck={false}
          />
          {choices.length > 0 && <LoginMenu label={t("machines.login")} choices={choices} pick={setInput} />}
          {valid && (
            <SureKey
              key={who}
              className="size-9"
              label={t("access.master")}
              sure={t("access.confirm")}
              run={() =>
                save.mutate(() => api.setMaster(machine, who), {
                  onSuccess: () => {
                    setOpen(false);
                    setInput("");
                  },
                })
              }
            >
              <Crown size={16} />
            </SureKey>
          )}
        </div>
      </Unfold>
    </>
  );
}

function GrantEditor({
  who,
  existing,
  draft,
  setDraft,
  wildcard,
  isLink,
  groups,
  busy,
  onSave,
  onRemove,
  onCancel,
}: {
  who: string;
  existing: boolean;
  draft: MachineGrant;
  setDraft: (g: MachineGrant) => void;
  wildcard?: boolean;
  isLink?: boolean;
  groups?: { id: number; name: string }[];
  busy: boolean;
  onSave: () => void;
  onRemove: () => void;
  onCancel?: () => void;
}) {
  const hasRight = !!(draft.admin || draft.bash || draft.all || draft.guilds?.length);
  return (
    <div className="px-2">
      <AccessFields value={draft} set={setDraft} wildcard={wildcard} isLink={isLink} groups={groups} />
      <div className="flex min-h-11 items-center gap-2 pt-1">
        {existing && !wildcard && (
          <SureKey className="size-9" label={t("machines.remove")} sure={t("term.revokeSure")} run={onRemove}>
            <Trash2 size={15} />
          </SureKey>
        )}
        <span className="flex-1" />
        {onCancel && <SecondKey onClick={onCancel}>{t("me.cancel")}</SecondKey>}
        <MainKey busy={busy} disabled={!who || !hasRight} onClick={onSave}>
          {t("manage.save")}
        </MainKey>
      </div>
    </div>
  );
}

/** Access roster for the host machine; host logins come from the apps query. */
export function MachineRoster({ machine }: { machine: string }) {
  const me = useMe().data;
  const people = (useApps().data?.logins ?? []).filter(ofWeb);
  const [editing, setEditing] = useState("");
  const [draft, setDraft] = useState<MachineGrant>({});
  const [candidate, setCandidate] = useState("");
  const save = useAccessWrite(machine);
  if (!me) return null;
  const full = (l: Login) => me.node + "/" + l.id;
  const master = people.find((l) => l.master)?.id;
  const owns = isMaster(me);
  const manages = owns || !!me.admin;
  const label = (id: string) => people.find((l) => full(l) === id)?.name ?? id;
  const rows = people
    .filter((l) => !l.master && (l.admin || l.bash || l.all || l.guilds?.length))
    .map((l) => ({ who: full(l), admin: !!l.admin, bash: !!l.bash, all: !!l.all, guilds: l.guilds }));
  const masterID = master ? me.node + "/" + master : "";
  const choices = people.map(full).filter((who) => who !== masterID && !rows.some((r) => r.who === who));
  const change = (who: string, g: MachineGrant = {}) => {
    setEditing(who);
    setDraft({ admin: g.admin, bash: g.bash, all: g.all, guilds: g.guilds });
  };
  const editor = (who: string, existing: boolean) => (
    <GrantEditor
      who={who}
      existing={existing}
      draft={draft}
      setDraft={setDraft}
      busy={save.isPending}
      onRemove={() => save.mutate(() => api.revokeAccess(machine, who), { onSuccess: () => setEditing("") })}
      onSave={() =>
        save.mutate(() => api.setAccess(machine, who, draft), {
          onSuccess: () => {
            setEditing("");
            setCandidate("");
          },
        })
      }
    />
  );
  return (
    <section className="py-2" aria-label={t("machines.roster")}>
      <div className="px-2 py-1 text-xs text-ink-3">{t("machines.roster")}</div>
      {!me.local && masterID && (
        <Field label={t("access.owner")}>
          <span className="truncate">{label(masterID)}</span>
        </Field>
      )}
      {me.local && <MachineMaster machine="host" node={me.node} current={masterID} candidates={people} />}
      {rows.map((r) => {
        const editable = manages && (owns || !r.admin) && r.who !== me.id;
        const selected = editing === r.who;
        return (
          <div key={r.who}>
            <Field label={label(r.who)} onClick={editable ? () => change(selected ? "" : r.who, r) : undefined} open={selected}>
              <span className="truncate text-ink-3">{tierLabel(r)}</span>
            </Field>
            {selected && editable && editor(r.who, true)}
          </div>
        );
      })}
      {manages && choices.length > 0 && (
        <>
          <LoginMenu
            label={t("machines.addUser")}
            choices={choices.map((id) => ({ id, name: label(id) }))}
            value={editing === "+" && choices.includes(candidate) ? label(candidate) : ""}
            pick={(id) => {
              setCandidate(id);
              change("+");
            }}
          />
          {editing === "+" && choices.includes(candidate) && editor(candidate, false)}
        </>
      )}
    </section>
  );
}

export const linkAccessQ = (id: string) => ({
  queryKey: ["machineAccess", "link:" + id] as const,
  queryFn: () => api.access("link:" + id),
  meta: { inside: true },
});

/** Provider-side roster for an outgoing Link (link:<id>): toggle wildcard access for everyone on
 *  the peer node, or add/edit/remove individual peer logins directly in the provider access table. */
export function LinkRoster({ link, peerName, candidates, headless }: { link: ServerLink; peerName: string; candidates: Login[]; headless?: boolean }) {
  const me = useMe().data;
  const machine = "link:" + link.id;
  const node = link.app ?? "";
  const { data } = useQuery({ ...linkAccessQ(link.id), enabled: !!node && !link.pairing });
  const guilds = useGuilds();
  const colors = useFolderColors();
  const machines = useMachines();
  const [editing, setEditing] = useState("");
  const [draft, setDraft] = useState<MachineGrant>({});
  const [input, setInput] = useState("");
  const save = useAccessWrite(machine);
  if (!me || !node || link.pairing) return null;

  const owns = isMaster(me);
  const manages = owns || !!me.admin;
  const mayUser = owns || !!me.all || !!me.admin || !!me.bash;
  const allGuilds = (guilds?.guilds ?? []).map((g) => shownGroup({ ...g, root: g.path }, colors, machines));
  const allowedGroups = (link.all ? allGuilds : allGuilds.filter((g) => link.groups?.includes(g.id))).filter((g) => mayUser || me.guilds?.includes(g.id));
  const users = data?.users ?? [];
  const wildcard = node + "/*";
  const wild = users.find((u) => u.who === wildcard);
  const memberRows = users.filter((u) => u.who !== wildcard);
  const full = (l: Login) => node + "/" + l.id;
  const personCandidates = candidates.filter((l) => isPersonLogin(node, l.id));
  const label = (id: string) => (id === wildcard ? t("link.peerEveryone", { node: peerName }) : (personCandidates.find((l) => full(l) === id)?.name ?? id));
  const menuChoices = personCandidates.filter((l) => !memberRows.some((r) => r.who === full(l))).map((l) => ({ id: l.id, name: l.name }));

  const openEditor = (who: string, g: MachineGrant = {}) => {
    setEditing(who);
    const hasAny = !!(g.admin || g.bash || g.all || g.guilds?.length);
    setDraft(hasAny ? { admin: !!g.admin, bash: !!g.bash, all: !!(g.all || g.admin || g.bash), guilds: g.guilds } : grantOfTier(mayUser ? "user" : "guilds", allowedGroups.length === 1 ? [allowedGroups[0]!.id] : []));
  };
  const toggleWildcard = (on: boolean) => {
    if (!manages) return;
    if (!on) {
      save.mutate(() => api.revokeAccess(machine, wildcard), { onSuccess: () => editing === wildcard && setEditing("") });
      return;
    }
    if (mayUser) {
      save.mutate(() => api.setAccess(machine, wildcard, grantOfTier("user")));
    } else if (allowedGroups.length) {
      save.mutate(() => api.setAccess(machine, wildcard, grantOfTier("guilds", allowedGroups.map((g) => g.id))));
    } else {
      openEditor(wildcard, {});
    }
  };

  const typed = input.trim();
  const targetWho = typed ? (typed.includes("/") ? typed : node + "/" + typed) : "";
  const validNew = !!targetWho && targetWho.startsWith(node + "/") && targetWho !== wildcard && !memberRows.some((r) => r.who === targetWho) && isPersonLogin(node, targetWho.slice(node.length + 1));
  const loginOf = (id: string) => (id.startsWith(node + "/") ? id.slice(node.length + 1) : id);
  const candidateByWho = new Map(personCandidates.map((l) => [full(l), l]));
  const otherCandidates = personCandidates.filter((l) => !memberRows.some((r) => r.who === full(l)));
  const scopeSummary = link.all
    ? t("link.scopeAllGroups", { agents: link.offered?.length ?? 0 })
    : t("link.scopeGroups", { agents: link.offered?.length ?? 0, groups: link.groups?.length ?? 0 });
  const groupNames = (ids?: number[]) => {
    if (!ids?.length) return "";
    const names = ids.map((id) => allGuilds.find((g) => g.id === id)?.name).filter(Boolean);
    return names.join("、");
  };

  const renderEditor = (who: string, existing: boolean) => (
    <GrantEditor
      who={who}
      existing={existing}
      draft={draft}
      setDraft={setDraft}
      wildcard={who === wildcard}
      isLink
      groups={allowedGroups}
      busy={save.isPending}
      onCancel={() => {
        setEditing("");
        setInput("");
      }}
      onRemove={() => save.mutate(() => api.revokeAccess(machine, who), { onSuccess: () => setEditing("") })}
      onSave={() =>
        save.mutate(() => api.setAccess(machine, who, draft), {
          onSuccess: () => {
            setEditing("");
            setInput("");
          },
        })
      }
    />
  );

  const wildRow = (
    <>
      <Field label={t("link.peerEveryone", { node: peerName })}>
        {wild && manages && (allowedGroups.length > 0 || !mayUser) ? (
          <button
            type="button"
            onClick={() => openEditor(editing === wildcard ? "" : wildcard, wild)}
            aria-expanded={editing === wildcard}
            className="g-press truncate rounded-md px-1.5 py-0.5 text-xs text-ink-3 outline-none hover:g-picked hover:text-ink"
          >
            {tierLabel(wild)}
          </button>
        ) : (
          wild && <span className="truncate text-ink-3">{tierLabel(wild)}</span>
        )}
        {manages ? (
          <Switch label={t("link.peerEveryone", { node: peerName })} on={!!wild} onChange={toggleWildcard} />
        ) : (
          !wild && <span className="text-ink-3">{t("manage.off")}</span>
        )}
      </Field>
      {wild && manages && <Unfold open={editing === wildcard}>{renderEditor(wildcard, true)}</Unfold>}
    </>
  );

  const memberList = memberRows.map((r) => {
    const editable = manages && (owns || !r.admin);
    const selected = editing === r.who;
    const person = candidateByWho.get(r.who);
    const displayName = person?.name || label(r.who);
    const shortLogin = loginOf(r.who);
    const cap = !r.admin && !r.bash && !r.all && r.guilds?.length ? groupNames(r.guilds) || tierCaps(r, true) : tierCaps(r, true);
    return (
      <div key={r.who}>
        <ItemRow
          id={`lm:${machine}:${r.who}`}
          face={<Avatar src={person?.avatar} name={displayName} size={36} pattern={personPattern(r.who)} />}
          name={
            <>
              <span className="truncate">{displayName}</span>
              {shortLogin && shortLogin !== displayName && <span className="truncate font-mono text-[11.5px] font-normal text-ink-4">{shortLogin}</span>}
            </>
          }
          line={
            <>
              {person && <Seen online={person.online} at={person.lastSeenAt || person.createdAt || 0} />}
              <span className="truncate">{cap}</span>
            </>
          }
          end={
            <span className="flex shrink-0 items-center gap-1.5 text-xs text-ink-2">
              <span>{tierLabel(r)}</span>
              {editable && <ChevronDown size={14} className={cn("text-ink-4 transition-transform", selected && "rotate-180 text-ink-2")} aria-hidden />}
            </span>
          }
          onClick={editable ? () => openEditor(selected ? "" : r.who, r) : undefined}
        />
        {editable && <Unfold open={selected}>{selected && renderEditor(r.who, true)}</Unfold>}
      </div>
    );
  });

  const discoveredList = manages && otherCandidates.length > 0 && (
    <>
      {otherCandidates.map((l) => {
        const id = full(l);
        const selected = editing === id;
        return (
          <div key={id}>
            <ItemRow
              id={`ld:${machine}:${id}`}
              faded={!selected}
              face={<Avatar src={l.avatar} name={l.name} size={36} pattern={personPattern(id)} />}
              name={<span className="truncate">{l.name}</span>}
              line={
                <>
                  <Seen online={l.online} at={l.lastSeenAt || l.createdAt || 0} />
                  <span className="truncate">{wild ? t("link.inheritsRule", { tier: tierLabel(wild) }) : t("link.notGranted")}</span>
                </>
              }
              end={<span className="shrink-0 text-xs text-ink-3">{selected ? t("link.collapse") : t("link.grantMember")}</span>}
              onClick={() => openEditor(selected ? "" : id, {})}
            />
            <Unfold open={selected}>{selected && renderEditor(id, false)}</Unfold>
          </div>
        );
      })}
    </>
  );

  const manualAdd = manages && (
    <>
      <AddItemRow
        id={`la:${machine}`}
        label={t("machines.addUser")}
        onClick={() => (editing === "+" ? setEditing("") : openEditor("+", {}))}
      />
      <Unfold open={editing === "+"}>
        <div className="flex items-center gap-2 px-2 py-1">
          <input
            className={box}
            aria-label={t("machines.login")}
            placeholder={t("machines.login")}
            value={input}
            onChange={(e) => setInput(e.target.value)}
            autoCapitalize="none"
            autoCorrect="off"
            autoComplete="off"
            spellCheck={false}
          />
          {menuChoices.length > 0 && <LoginMenu label={t("machines.login")} choices={menuChoices} pick={setInput} />}
        </div>
        {renderEditor(validNew ? targetWho : "", false)}
      </Unfold>
    </>
  );

  if (headless) {
    return (
      <section aria-label={t("link.whoUses")}>
        {wildRow}
        {memberList}
        {discoveredList}
        {manualAdd}
      </section>
    );
  }

  return (
    <div className="flex flex-col" aria-label={t("link.whoUses")}>
      {!link.on && <p className="m-0 px-2.5 pt-2 text-xs text-ink-3">{t("link.pausedRoster")}</p>}
      <Block title={t("link.defaultRule")} note={scopeSummary}>
        {wildRow}
      </Block>
      <Block title={t("link.authorizedMembers")}>
        {memberRows.length > 0 ? memberList : <p className="m-0 px-2.5 py-2 text-sm text-ink-3">{t("manage.none")}</p>}
      </Block>
      {manages && (
        <Block title={t("link.otherPeerMembers", { node: peerName })} note={wild ? t("link.inheritsRule", { tier: tierLabel(wild) }) : t("link.notGranted")}>
          {discoveredList}
          {manualAdd}
        </Block>
      )}
    </div>
  );
}
