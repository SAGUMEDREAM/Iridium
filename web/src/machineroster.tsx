import { useQuery } from "./api/query";
import { Menu } from "@base-ui/react/menu";
import { ChevronDown } from "lucide-react";
import { useState } from "react";
import { api } from "./api/client";
import type { Agent, Login, ServerLink } from "./api/types.gen";
import { ofWeb } from "./apps";
import { isSeat } from "./chat/channel/setup";
import { personPattern, who } from "./who";
import { useFolderColors } from "./colors";
import { canUseAll, isMaster, useApps, useMachines, useMe } from "./data";
import { AccessPopover, grantOfTier, shownGroup, tierCaps, tierLabel, useAccessWrite, writeAccess } from "./guest";
import { useGuilds } from "./guilds";
import { t } from "./i18n";
import { AddItemRow, ItemRow, Seen } from "./itemrow";
import { Block, FIELD_LINE, Field, Unfold } from "./rows";
import { AGENTS, Avatar, cn, MENU_ITEM, MenuPortal, Switch } from "./ui";

const box = "g-field no-ring h-9 min-w-0 flex-1 rounded-md px-2 text-sm";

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

/** Access roster for the host machine; host logins come from the apps query. */
export function MachineRoster({ machine }: { machine: string }) {
  const me = useMe().data;
  const people = (useApps().data?.logins ?? []).filter(ofWeb);
  const [candidate, setCandidate] = useState("");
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
  const choices = people.map(full).filter((id) => id !== masterID && !rows.some((r) => r.who === id));
  return (
    <section className="py-2" aria-label={t("machines.roster")}>
      <div className="px-2 py-1 text-xs text-ink-3">{t("machines.roster")}</div>
      {masterID && (
        <Field label={t("access.owner")}>
          <span className="truncate">{label(masterID)}</span>
        </Field>
      )}
      {rows.map((r) => {
        const editable = manages && (owns || !r.admin) && r.who !== me.id;
        if (!editable) {
          return (
            <Field key={r.who} label={label(r.who)}>
              <span className="truncate text-ink-3">{tierLabel(r)}</span>
            </Field>
          );
        }
        return (
          <AccessPopover key={r.who} machine={machine} who={r.who} value={r} allowMaster>
            {({ open, triggerRef, onClick }) => (
              <div ref={triggerRef}>
                <Field label={label(r.who)} onClick={onClick} open={open}>
                  <span className="truncate text-ink-3">{tierLabel(r)}</span>
                </Field>
              </div>
            )}
          </AccessPopover>
        );
      })}
      {manages && choices.length > 0 && (
        <>
          <LoginMenu
            label={t("machines.addUser")}
            choices={choices.map((id) => ({ id, name: label(id) }))}
            value={choices.includes(candidate) ? label(candidate) : ""}
            pick={setCandidate}
          />
          {candidate && choices.includes(candidate) && (
            <AccessPopover
              key={candidate}
              machine={machine}
              who={candidate}
              allowMaster
              defaultOpen
              onOpenChange={(open) => {
                if (!open) setCandidate("");
              }}
            >
              {({ open, triggerRef, onClick }) => (
                <div ref={triggerRef}>
                  <Field label={label(candidate)} onClick={onClick} open={open}>
                    <span className="truncate text-ink-3">{t("access.none")}</span>
                  </Field>
                </div>
              )}
            </AccessPopover>
          )}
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
 *  the peer node, or pick/change/remove peer logins via immediate-apply AccessPopover. */
export function LinkRoster({ link, peerName, candidates, headless }: { link: ServerLink; peerName: string; candidates: Login[]; headless?: boolean }) {
  const me = useMe().data;
  const machine = "link:" + link.id;
  const node = link.app ?? "";
  const { data } = useQuery({ ...linkAccessQ(link.id), enabled: !!node && !link.pairing });
  const guilds = useGuilds();
  const colors = useFolderColors();
  const machines = useMachines();
  const [adding, setAdding] = useState(false);
  const [input, setInput] = useState("");
  const save = useAccessWrite(machine);
  if (!me || !node || link.pairing) return null;

  const owns = isMaster(me);
  const manages = owns || !!me.admin;
  const mayUser = owns || canUseAll(me);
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

  const toggleWildcard = (on: boolean) => {
    if (!manages) return;
    if (!on) {
      save.mutate(() => writeAccess(machine, wildcard, {}));
      return;
    }
    if (mayUser) {
      save.mutate(() => writeAccess(machine, wildcard, grantOfTier("user")));
    } else if (allowedGroups.length) {
      save.mutate(() => writeAccess(machine, wildcard, grantOfTier("guilds", allowedGroups.map((g) => g.id))));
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

  const wildRow = (
    <Field label={t("link.peerEveryone", { node: peerName })}>
      {wild && manages && (allowedGroups.length > 0 || !mayUser) ? (
        <AccessPopover machine={machine} who={wildcard} value={wild} wildcard isLink groups={allowedGroups}>
          {({ open, triggerRef, onClick }) => (
            <button
              ref={triggerRef}
              type="button"
              onClick={onClick}
              aria-expanded={open}
              className="g-press truncate rounded-md px-1.5 py-0.5 text-xs text-ink-3 outline-none hover:g-picked hover:text-ink"
            >
              {tierLabel(wild)}
            </button>
          )}
        </AccessPopover>
      ) : (
        wild && <span className="truncate text-ink-3">{tierLabel(wild)}</span>
      )}
      {manages ? (
        <Switch label={t("link.peerEveryone", { node: peerName })} on={!!wild} onChange={toggleWildcard} />
      ) : (
        !wild && <span className="text-ink-3">{t("manage.off")}</span>
      )}
    </Field>
  );

  const memberList = memberRows.map((r) => {
    const editable = manages && (owns || !r.admin);
    const person = candidateByWho.get(r.who);
    const displayName = person?.name || label(r.who);
    const shortLogin = loginOf(r.who);
    const cap = !r.admin && !r.bash && !r.all && r.guilds?.length ? groupNames(r.guilds) || tierCaps(r, true) : tierCaps(r, true);
    const row = (open: boolean, onClick?: () => void) => (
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
            {editable && <ChevronDown size={14} className={cn("text-ink-4 transition-transform", open && "rotate-180 text-ink-2")} aria-hidden />}
          </span>
        }
        onClick={onClick}
      />
    );
    if (!editable) return <div key={r.who}>{row(false)}</div>;
    return (
      <AccessPopover key={r.who} machine={machine} who={r.who} value={r} isLink groups={allowedGroups}>
        {({ open, triggerRef, onClick }) => <div ref={triggerRef}>{row(open, onClick)}</div>}
      </AccessPopover>
    );
  });

  const discoveredList = manages && otherCandidates.length > 0 && (
    <>
      {otherCandidates.map((l) => {
        const id = full(l);
        return (
          <AccessPopover key={id} machine={machine} who={id} isLink groups={allowedGroups}>
            {({ triggerRef, onClick }) => (
              <div ref={triggerRef}>
                <ItemRow
                  id={`ld:${machine}:${id}`}
                  face={<Avatar src={l.avatar} name={l.name} size={36} pattern={personPattern(id)} />}
                  name={<span className="truncate">{l.name}</span>}
                  line={
                    <>
                      <Seen online={l.online} at={l.lastSeenAt || l.createdAt || 0} />
                      <span className="truncate">{wild ? t("link.inheritsRule", { tier: tierLabel(wild) }) : t("link.notGranted")}</span>
                    </>
                  }
                  end={<span className="shrink-0 text-xs text-ink-3">{t("link.grantMember")}</span>}
                  onClick={onClick}
                />
              </div>
            )}
          </AccessPopover>
        );
      })}
    </>
  );

  const manualAdd = manages && (
    <>
      <AddItemRow
        id={`la:${machine}`}
        label={t("machines.addUser")}
        onClick={() => setAdding((v) => !v)}
      />
      <Unfold open={adding}>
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
          <AccessPopover
            machine={machine}
            who={targetWho}
            isLink
            groups={allowedGroups}
            onSaved={() => {
              setAdding(false);
              setInput("");
            }}
          >
            {({ open, busy, triggerRef, onClick }) => (
              <button
                ref={triggerRef}
                type="button"
                disabled={!validNew || busy}
                aria-expanded={open}
                onClick={onClick}
                className="g-press flex h-9 shrink-0 items-center gap-1 rounded-md g-field px-2.5 text-xs font-medium text-ink disabled:opacity-40"
              >
                {t("link.grantMember")}
                <ChevronDown size={13} className={cn("text-ink-4 transition-transform", open && "rotate-180")} aria-hidden />
              </button>
            )}
          </AccessPopover>
        </div>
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
