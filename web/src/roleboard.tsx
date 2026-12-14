// Roles and the name pool share one settings page. Both strips keep their scroll offset
// while a card is open, and a linked node has its own list and permission checks.
import { Menu } from "@base-ui/react/menu";
import { useQueryClient } from "@tanstack/react-query";
import { ChevronDown, Pencil, Trash2 } from "lucide-react";
import { useRef, useState, type ReactNode } from "react";
import { api, ApiError } from "./api/client";
import { useQuery } from "./api/query";
import { PersonaMax, type Agent, type HostPersona, type Role, type RolePatch } from "./api/types.gen";
import { MainKey } from "./card";
import { PresetList, useDraft, type Draft } from "./chat/channel/pick";
import { validNick } from "./chat/channel/lib";
import { choicesQ, draftDefault, draftEffort, HERE, knownModel, pickedEffort, type At } from "./chat/choices";
import { CardEffortLine, CardRunsLine, EffortFoot, ModelList, pickedKey, presetName } from "./chat/meters";
import { Choose } from "./choose";
import { ColorDots } from "./colors";
import { agentsQ, useAllAccess } from "./data";
import { asDataURL, FacePick } from "./facepick";
import { BRAND, CARD_GAP, cardTint, useHueNumbers } from "./hues";
import { t, useLang } from "./i18n";
import { NamePoolEditor, NamePoolStrip } from "./namepool";
import { namePoolQ } from "./namepoolopen";
import { CardStrip, LIFT, LIFT_UNDER, Line, NewCard, Page, PAPER, slot, stack, stripTitle } from "./roledeck";
import { HostPersonas, PersonaEditor } from "./persona";
import { Crop } from "./profile";
import { effortName, roleListsFor, useRoles } from "./roles";
import { showRole, useRoleShown } from "./rolesopen";
import { SureFoot, Unfold } from "./rows";
import { errText, toast } from "./toast";
import { MenuItems, type MenuItem } from "./sidebar";
import { agentName, AGENTS, ago, cn, fine, Logo, MenuPortal, PHONE, useLongPress, useMedia, useMenuAt, useMinute, usePointAnchor } from "./ui";

const POPUP = "g-unfold glass thick float rounded-lg p-1.5 text-ink outline-none";
/** What a refused change says: a name taken or not one, else the server's words. */
const refused = (e: unknown) =>
  e instanceof ApiError && e.status === 409 ? t("channel.nickTaken") : e instanceof ApiError && e.status === 400 && /^name:/.test(e.message) ? t("channel.nickBad") : errText(e);

/** The page: the cards, or one of them whole (rolesopen.ts showRole), sliding from one to the other. */
export function RoleBoard({
  header,
  node,
  readOnly,
  offeredAgents,
  showPool,
}: {
  header?: (count: number) => ReactNode;
  node?: string;
  readOnly?: boolean;
  offeredAgents?: Agent[];
  showPool?: boolean;
} = {}) {
  useLang();
  const localAccess = useAllAccess();
  const poolVisible = showPool ?? (node ? !readOnly : localAccess);
  const pool = useQuery({ ...namePoolQ(node), enabled: poolVisible });
  const roleScroll = useRef(0);
  const poolScroll = useRef(0);
  const small = useMedia(PHONE);
  const short = useMedia("(max-height: 700px)");
  const little = small || short;
  const under = little ? 16 : 30;
  const at = useRoleShown();
  const roles = useRoles(node);
  const infos = useQuery(agentsQ).data ?? [];
  const role = roles.find((r) => r.id === at);
  const fresh = !readOnly && at.startsWith("new:") ? (at.slice(4) as Agent) : null;
  // A role gone meanwhile (deleted here or elsewhere): the cards.
  const inPool = poolVisible && at.startsWith("pool:");
  const view = role ? role.id : fresh || inPool ? at : "";
  // Back to the cards: from the right as it came; to a card: in from the right.
  // None as it opens: the window unfolding is its coming.
  const [was, setWas] = useState(view);
  const [dir, setDir] = useState<"" | "fwd" | "back">("");
  if (view !== was) {
    setDir(view === "" ? "back" : "fwd");
    setWas(view);
  }
  const kinds = AGENTS.filter((k) =>
    node ? offeredAgents?.includes(k) || roles.some((r) => r.agent === k) : infos.some((a) => a.agent === k && !a.missing) || roles.some((r) => r.agent === k),
  );
  const creatable = node ? (offeredAgents ?? kinds) : kinds.filter((k) => infos.some((a) => a.agent === k && !a.missing));
  // Each its face's colour, a mark's its agent's, only nudged apart from one alike (the hand's).
  const hues = useHueNumbers(
    roles.map((r): [string, string | undefined, number | undefined] => [`role:${r.id}`, r.avatar, BRAND[r.agent]]),
    CARD_GAP,
  );
  const hueOf = (key: string) => hues.get(key) ?? 250;
  const kindName = (k: Agent) => (!node && infos.find((a) => a.agent === k)?.name) || agentName(k);
  return (
    <div key={`${node ?? ""}:${view}`} data-dir={dir === "back" ? "back" : undefined} className={cn("flex min-h-0 flex-1 flex-col", dir && "g-slide")}>
      {role ? (
        <Editor role={role} hue={hueOf(`role:${role.id}`)} node={node} readOnly={readOnly} kinds={kinds} kindName={kindName} />
      ) : fresh ? (
        <Maker first={fresh} roles={roles} kinds={creatable} kindName={kindName} node={node} />
      ) : inPool ? (
        <NamePoolEditor at={at.slice(5)} pool={pool.data} node={node} readOnly={readOnly} />
      ) : (
        <>
          {header ? header(roles.length) : <h2 className="m-0 shrink-0 px-4 pt-4 text-xl font-semibold @[520px]:px-6">{poolVisible ? t("role.board") : t("role.title")}</h2>}
          <div
            className={cn(
              "role-decks no-bar flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto pt-2 pb-3",
              little ? "[--card-w:112px] [--card-h:146px] [--over:16px]" : "[--card-w:152px] [--card-h:208px] [--over:30px]",
            )}
          >
            <section className="shrink-0">
              <h3 className={stripTitle}>
                {t("role.templates")}
                <span className="text-xs font-normal text-ink-3 tabular-nums">{roles.length}</span>
              </h3>
              <CardStrip label={t("role.templates")} left={roleScroll}>
                <div className={stack}>
                  {roles.map((r) => (
                    <div className={slot} key={r.id}>
                      <RoleCardKey role={r} hue={hueOf(`role:${r.id}`)} small={little} under={under} node={node} readOnly={readOnly} />
                    </div>
                  ))}
                  {!readOnly && creatable.length > 0 && <NewCard label={t("role.new")} small={little} onClick={() => showRole(`new:${creatable[0]}`)} />}
                  {!roles.length && (readOnly || !creatable.length) && <p className="text-sm text-ink-3">{t("manage.none")}</p>}
                </div>
              </CardStrip>
            </section>
            {poolVisible && (
              <NamePoolStrip left={poolScroll} small={little} pool={pool.data} node={node} readOnly={readOnly} error={pool.error} retry={() => void pool.refetch()} />
            )}
          </div>
        </>
      )}
    </div>
  );
}

/** What a card says of what runs it: its model by its kind's name (none set: the agent's
 *  default; none where not known), dsh's mode beside it where one is set; the effort a start of
 *  it is at (its own, else the level last picked for that model; none, the agent's own, not
 *  said), the key it starts with beside it (UltraCode), as the hand's cards say it. */
function useRuns({
  agent,
  model = "",
  effort = "",
  preset = "",
  attach = "",
  node,
}: {
  agent: Agent;
  model?: string;
  effort?: string;
  preset?: string;
  attach?: string;
  node?: string;
}) {
  const lang = useLang();
  const at: At = node ? { node } : HERE;
  const asked = useQuery(choicesQ(agent, at)).data;
  const entry = model ? asked?.models.find((m) => m.value === model || m.resolved === model) : draftDefault(asked).def;
  const name = entry ? (knownModel(entry.value) ? entry.name : "") : knownModel(model) ? model : "";
  const level = draftEffort(asked, model, effort || pickedEffort(asked, model));
  const mode = preset
    ? presetName(
        preset,
        asked?.presets?.presets.find((p) => p.id === preset),
      )
    : "";
  const key = pickedKey(asked?.attached, lang, attach, preset || asked?.presets?.default || "");
  const levels = entry?.efforts ?? asked?.efforts;
  // None set nor picked before: the agent's own default, not known (Claude does not say it): 默认.
  return { model: name, mode, level, levels, name: (l: string) => effortName(l, entry), key };
}

/** A persona's first line, as a card shows it (a heading's # gone). */
const introOf = (persona?: string) =>
  persona
    ?.split("\n")
    .find((l) => l.trim())
    ?.replace(/^#+\s*/, "") ?? "";

/** A role's card as the empty channel's hand draws it (chat/channel/hand.tsx CardKey): a band of
 *  its colour over the paper, the face crossing its edge, the name, the agent, its model (dsh's
 *  mode after it), its effort (the mark of the key it starts with after it), its persona's first line, a line each, kept as tall when empty. big: the editor's, larger;
 *  face: its face a key (pressed, a picture chosen for it). */
/** setEffort: its effort's chip a slider, a level let go of on it saved as the role's. */
function RoleCard({
  name,
  faint,
  agent,
  avatar,
  tint,
  runs,
  big,
  little,
  face,
  setEffort,
}: {
  name: string;
  faint?: boolean;
  agent: Agent;
  avatar?: string;
  tint: string;
  runs: ReturnType<typeof useRuns>;
  intro?: string;
  big?: boolean;
  little?: boolean;
  face?: { label: string; run: () => void };
  setEffort?: (level: string) => void;
}) {
  const disc = cn(
    "role-face relative mb-auto grid shrink-0 place-items-center overflow-hidden rounded-face bg-paper text-ink shadow-[0_0_0_0.5px_var(--edge)]",
    big ? "size-20" : little ? "size-10" : "size-14",
  );
  const pic = avatar ? <img src={avatar} alt="" draggable={false} className="size-full object-cover" /> : <Logo agent={agent} size={big ? 42 : little ? 22 : 30} />;
  const small = big ? "text-[13px] leading-5" : little ? "text-[11px] leading-4" : "text-[11.5px] leading-4";
  return (
    <>
      <span
        aria-hidden
        className={cn("absolute inset-x-0 top-0 transition-[background-color] duration-(--dur-3) ease-(--ease-out)", little ? "h-[35%]" : "h-[42%]")}
        style={{ backgroundColor: `color-mix(in srgb, ${tint} 22%, var(--paper))` }}
      />
      {face ? (
        <button
          type="button"
          aria-label={face.label}
          title={face.label}
          onClick={face.run}
          className={cn(
            disc,
            "g-press cursor-pointer outline-none hover:shadow-[0_0_0_0.5px_var(--edge),0_4px_14px_rgba(0,0,0,0.14)] focus-visible:ring-2 focus-visible:ring-ink/30",
          )}
        >
          {pic}
        </button>
      ) : (
        <span className={disc}>{pic}</span>
      )}
      <span
        className={cn(
          "relative block shrink-0 truncate font-semibold",
          big ? "text-[20px] leading-7" : little ? "text-[13.5px] leading-5" : "text-[15px] leading-5",
          faint && "text-ink-4",
        )}
      >
        {name}
      </span>
      <small className={cn("relative mt-0.5 flex min-w-0 items-center gap-1 text-ink-3", small)}>
        <Logo agent={agent} size={big ? 13 : 11} className="shrink-0" />
        <span className="truncate">{agentName(agent)}</span>
      </small>
      <CardRunsLine text={runs.model} more={runs.mode} className={cn("text-ink-3", small, big ? "min-h-5" : "min-h-4")} />
      <CardEffortLine
        level={runs.level}
        levels={runs.levels}
        name={runs.name}
        set={setEffort}
        mark={runs.key}
        small={little}
        className={cn("text-ink-3", small, big ? "min-h-5" : "min-h-4")}
      />
    </>
  );
}

/** A role's card on the strip, filling its place: pressed, the role whole. small: a phone's. under:
 *  the strip at its right the next card lies on, its words kept out of it. */
/** Its effort's chip dragged: the role's effort saved (as its page's slider saves it), shown at
 *  once, put back if it was not taken. Its press is a key over the whole card, under its words, so
 *  the chip, a slider of its own, is not inside a button. */
function RoleCardKey({ role, hue, small, under, node, readOnly }: { role: Role; hue: number; small?: boolean; under: number; node?: string; readOnly?: boolean }) {
  const qc = useQueryClient();
  const runs = useRuns({ ...role, node });
  const [menuAt, setMenuAt] = useMenuAt();
  const anchor = usePointAnchor(menuAt);
  const lists = roleListsFor(node);
  const put = (p: Partial<Role> | Role) => qc.setQueriesData<Role[]>(lists, (old) => old?.map((r) => (r.id === role.id ? { ...r, ...p } : r)));
  const setEffort = async (effort: string) => {
    const was = role.effort ?? "";
    put({ effort });
    try {
      put(await (node ? api.patchRole(role.id, { effort }, node) : api.patchRole(role.id, { effort })));
    } catch (e) {
      put({ effort: was });
      toast(t("err.action"), { error: true, description: refused(e) });
    }
  };
  const remove = async () => {
    try {
      await (node ? api.deleteRole(role.id, node) : api.deleteRole(role.id));
      qc.setQueriesData<Role[]>(lists, (old) => old?.filter((r) => r.id !== role.id));
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    }
  };
  const menuItems: MenuItem[] = [
    { icon: <Pencil size={15} />, label: t("hand.edit"), run: () => showRole(role.id) },
    { icon: <Trash2 size={15} />, label: t("role.delete"), sure: t("role.deleteSure"), run: () => void remove() },
  ];
  const lp = useLongPress(setMenuAt, { suppressTouchClick: true });
  return (
    <>
      <div
        {...(readOnly ? {} : lp)}
        onContextMenu={
          readOnly
            ? undefined
            : (e) => {
                if (lp.onContextMenu(e)) return;
                e.preventDefault();
                setMenuAt({ x: e.clientX, y: e.clientY });
              }
        }
        className={cn(LIFT, LIFT_UNDER, "role-card size-full", small ? "p-2.5" : "p-3.5")}
        style={{ paddingRight: under + (small ? 0 : 8) }}
      >
        <button type="button" aria-label={role.name} onClick={() => showRole(role.id)} className="absolute inset-0 rounded-[16px] outline-none" />
        <RoleCard
          name={role.name}
          agent={role.agent}
          avatar={role.avatar}
          tint={cardTint(hue, role.color)}
          runs={runs}
          intro={introOf(role.persona)}
          little={small}
          setEffort={readOnly ? undefined : (l) => void setEffort(l)}
        />
      </div>
      {!readOnly && (
        <Menu.Root open={!!menuAt} onOpenChange={(open) => !open && setMenuAt(null)}>
          <MenuPortal>
            <Menu.Positioner anchor={anchor} side="bottom" align="start" sideOffset={4} collisionPadding={8} className="z-50">
              <MenuItems items={menuItems} label={role.name} />
            </Menu.Positioner>
          </MenuPortal>
        </Menu.Root>
      )}
    </>
  );
}

/** A phone's head of the page: the face on a square of the card's colour (face: a key that
 *  changes it), and beside it the name (a title, typed in place) over its agent. */
function Head({ tint, agent, avatar, face, children }: { tint: string; agent: Agent; avatar?: string; face?: { label: string; run: () => void }; children: ReactNode }) {
  const disc = "grid size-13 place-items-center overflow-hidden rounded-face bg-paper shadow-[0_0_0_0.5px_var(--edge)]";
  const pic = avatar ? <img src={avatar} alt="" draggable={false} className="size-full object-cover" /> : <Logo agent={agent} size={26} />;
  return (
    <div className="flex items-center gap-4 pb-3">
      <span
        className="grid size-18 shrink-0 place-items-center rounded-[18px] transition-[background-color] duration-(--dur-3)"
        style={{ backgroundColor: `color-mix(in srgb, ${tint} 22%, var(--paper))` }}
      >
        {face ? (
          <button type="button" aria-label={face.label} onClick={face.run} className={cn(disc, "g-press outline-none focus-visible:ring-2 focus-visible:ring-ink/30")}>
            {pic}
          </button>
        ) : (
          <span className={disc}>{pic}</span>
        )}
      </span>
      <div className="flex min-w-0 flex-1 flex-col">{children}</div>
    </div>
  );
}

/** The name typed in place, no box (a line under it while it is typed in): saved as it is left or
 *  Enter is pressed, if changed; Esc puts back what it was. One refused goes back too. title: a
 *  phone's head's, large; else a line's value, at its right. */
function NameIn({
  value,
  save,
  enter,
  autoFocus,
  placeholder,
  onChange,
  title,
  optional,
}: {
  value: string;
  optional?: boolean;
  save?: (v: string) => Promise<boolean>;
  enter?: () => void;
  autoFocus?: boolean;
  placeholder?: string;
  onChange?: (v: string) => void;
  title?: boolean;
}) {
  const [v, setV] = useState(value);
  const [was, setWas] = useState(value);
  if (value !== was) {
    setWas(value);
    setV(value);
  }
  const bad = v.trim() !== "" && !validNick(v.trim());
  const commit = (current: string) => {
    const next = current.trim();
    if (!save) return;
    if ((!optional && !next) || next === value || bad) return setV(value);
    void save(next).then((ok) => ok || setV(value));
  };
  return (
    <input
      aria-label={optional ? t("role.agentName") : t("role.name")}
      aria-invalid={bad}
      value={v}
      maxLength={32}
      autoFocus={autoFocus}
      placeholder={placeholder}
      onChange={(e) => (setV(e.target.value), onChange?.(e.target.value))}
      onBlur={(e) => commit(e.currentTarget.value)}
      onKeyDown={(e) => {
        if (e.nativeEvent.isComposing || e.keyCode === 229) return;
        if (e.key === "Enter") enter ? enter() : e.currentTarget.blur();
        if (e.key === "Escape" && save && v !== value) {
          e.preventDefault();
          e.stopPropagation();
          e.currentTarget.value = value;
          setV(value);
          e.currentTarget.blur();
        }
      }}
      className={cn(
        "no-ring w-full min-w-0 rounded-none bg-transparent outline-none placeholder:text-ink-4 focus:shadow-[inset_0_-1.5px_0_var(--edge)]",
        title ? "h-9 text-[22px] font-semibold tracking-[0.005em]" : "h-9 text-right text-[15px] text-ink-2 focus:text-ink",
        bad && "text-err",
      )}
    />
  );
}

/** The heading of a part of the page that is no line (设定): a line's height, its name alone. */
function Part({ children }: { children: ReactNode }) {
  return <div className="flex min-h-12 items-center gap-2 text-[15px]">{children}</div>;
}

/** What a role starts with, the start picker's parts (chat/channel/pick.tsx useDraft, as the +
 *  panel's and 邀请's menu has them) a line each: its model in a menu of its kind's models (none
 *  set: the agent's default ticked); under it the effort slider, the key it starts with at its
 *  right (UltraCode), where the model has levels or the agent a key; dsh's modes, where it has
 *  more than one. Each folds away (slides) where the agent or the model has none; their words as
 *  the page's rows'. set: as useDraft's. loose: effort is the level a start would run at, none set
 *  (EffortSlider's). */
function Picks({
  agent,
  model,
  effort,
  loose,
  preset,
  attach,
  node,
  set,
}: {
  agent: Agent;
  model: string;
  effort: string;
  loose: boolean;
  preset: string;
  attach: string;
  node?: string;
  set: (p: Draft) => void | Promise<boolean>;
}) {
  const at: At = node ? { node } : HERE;
  const d = useDraft({ agent, at, model, effort, preset, attach, set });
  return (
    <>
      <ModelPick d={d} />
      <Unfold open={d.v.levels.length > 1 || !!d.feat}>
        <div className="-mx-2.5">
          <EffortFoot page loose={loose} levels={d.v.levels} level={d.v.level} setEffort={d.setEffort} featKey={d.featKey} featTag={d.featTag} name={d.name} />
        </div>
      </Unfold>
      <Unfold open={d.presets.length > 1}>
        <PresetList page presets={d.presets} now={d.now} set={d.setPreset} className="-mx-2.5" />
      </Unfold>
    </>
  );
}

/** The model a role runs, in a menu of its kind's models (ModelList, the models alone). */
function ModelPick({ d }: { d: ReturnType<typeof useDraft> }) {
  // The menu opens to the side with more room.
  const key = useRef<HTMLButtonElement>(null);
  const [up, setUp] = useState(false);
  if (!d.v.models.length) return <Line label={t("composer.model")}>{t("manage.default")}</Line>;
  return (
    <Line label={t("composer.model")}>
      <Menu.Root
        onOpenChange={(o) => {
          const r = key.current?.getBoundingClientRect();
          if (o && r) setUp(r.top + r.height / 2 > window.innerHeight / 2);
        }}
      >
        <Menu.Trigger
          ref={key}
          aria-label={t("composer.model")}
          className="g-press -mr-1.5 flex h-9 min-w-0 cursor-default items-center gap-1 rounded-md px-2.5 text-[15px] text-ink-2 outline-none hover:g-picked data-popup-open:g-picked"
        >
          <span className="min-w-0 truncate">{d.v.name || d.v.def?.name}</span>
          <ChevronDown size={15} className="shrink-0 text-ink-4" />
        </Menu.Trigger>
        <MenuPortal>
          <Menu.Positioner side={up ? "top" : "bottom"} align="end" sideOffset={6} collisionPadding={8} className="z-50">
            <Menu.Popup
              finalFocus={false}
              className={cn(POPUP, "flex max-h-[min(calc(560px*var(--s)),var(--available-height))] w-[min(calc(280px*var(--s)),calc(100vw-16px))] flex-col")}
            >
              <ModelList models={d.models} value={d.v.value} pickModel={d.pickModel} levels={[]} level="" setEffort={async () => false} />
            </Menu.Popup>
          </Menu.Positioner>
        </MenuPortal>
      </Menu.Root>
    </Line>
  );
}

function ColourPick({ value, set }: { value: string; set: (color: string) => void }) {
  return (
    <Line label={t("role.colour")}>
      <ColorDots value={value} onChange={set} />
    </Line>
  );
}

/** One role whole: each change saved as it is made, or static read-only when viewing a peer without admin. */
function Editor({ role, hue, node, readOnly, kinds, kindName }: { role: Role; kinds: Agent[]; kindName: (k: Agent) => string; hue: number; node?: string; readOnly?: boolean }) {
  const qc = useQueryClient();
  const phone = useMedia(PHONE);
  const now = useMinute();
  const runs = useRuns({ ...role, node });
  const at: At = node ? { node } : HERE;
  const lists = roleListsFor(node);
  // A picture chosen for the face, cropped round under its line as 编辑资料's is.
  const [picture, setPicture] = useState<string | null>(null);
  const file = useRef<HTMLInputElement>(null);
  const patch = async (p: RolePatch) => {
    try {
      const got = await (node ? api.patchRole(role.id, p, node) : api.patchRole(role.id, p));
      // Shown at once; the list is asked again as the change is carried (roles.tsx useRoles).
      qc.setQueriesData<Role[]>(lists, (old) => old?.map((r) => (r.id === got.id ? got : r)));
      return true;
    } catch (e) {
      toast(t("err.action"), { error: true, description: refused(e) });
      return false;
    }
  };
  const remove = async () => {
    try {
      await (node ? api.deleteRole(role.id, node) : api.deleteRole(role.id));
      showRole("");
      qc.setQueriesData<Role[]>(lists, (old) => old?.filter((r) => r.id !== role.id));
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    }
  };
  const asked = useQuery(choicesQ(role.agent, at)).data;
  // Another model: its effort let go of where that model has no such level.
  const pick = ({ model, ...p }: Draft) => patch(model === undefined ? p : { ...p, model, ...(role.effort && !draftEffort(asked, model, role.effort) ? { effort: "" } : {}) });
  const drop = () => setPicture((old) => (old && URL.revokeObjectURL(old), null));
  const upload = (f: File) => setPicture((old) => (old && URL.revokeObjectURL(old), URL.createObjectURL(f)));
  const face = readOnly ? undefined : { label: t("profile.upload"), run: () => file.current?.click() };
  const tint = cardTint(hue, role.color);
  return (
    <Page
      tail={readOnly ? <span className="ml-auto text-xs text-ink-3">{t("role.readOnly")}</span> : undefined}
      card={
        <div className={cn(PAPER, "p-4")}>
          <RoleCard big name={role.name} agent={role.agent} avatar={role.avatar} tint={tint} runs={runs} intro={introOf(role.persona)} face={face} />
        </div>
      }
      head={
        <Head tint={tint} agent={role.agent} avatar={role.avatar} face={face}>
          {readOnly ? (
            <span className="truncate text-[22px] font-semibold tracking-[0.005em]">{role.name}</span>
          ) : (
            <NameIn title key={role.id} value={role.name} save={(name) => patch({ name })} />
          )}
          <span className="flex items-center gap-1.5 text-[13.5px] text-ink-3">
            <Logo agent={role.agent} size={13} className="shrink-0" />
            {agentName(role.agent)}
          </span>
        </Head>
      }
    >
      {readOnly ? (
        <>
          {!phone && (
            <Line label={t("role.name")}>
              <span className="truncate">{role.name}</span>
            </Line>
          )}
          <Line label={t("role.agentName")}>
            <span className="truncate">{role.agentName || t("role.drawName")}</span>
          </Line>
          <Line label={t("composer.model")}>
            <span className="truncate">{runs.model || t("manage.default")}</span>
          </Line>
          {runs.level && (
            <Line label={t("composer.effort")}>
              <span>{runs.name(runs.level)}</span>
            </Line>
          )}
          {runs.mode && (
            <Line label={t("composer.mode")}>
              <span>{runs.mode}</span>
            </Line>
          )}
          <Part>{t("profile.persona")}</Part>
          <div className="whitespace-pre-wrap text-sm leading-6 text-ink-2">{role.persona || t("manage.none")}</div>
          {!!role.used && (
            <>
              <div className="h-3" />
              <Line label={t("role.used")}>
                <span>{ago(role.used, now)}</span>
              </Line>
            </>
          )}
        </>
      ) : (
        <>
          <input
            ref={file}
            type="file"
            accept="image/png,image/jpeg,image/webp"
            hidden
            onChange={(e) => {
              const f = e.target.files?.[0];
              e.target.value = "";
              if (f) upload(f);
            }}
          />
          {!phone && (
            <Line label={t("role.name")}>
              <NameIn key={role.id} value={role.name} save={(name) => patch({ name })} />
            </Line>
          )}
          <Line label={t("role.agentName")}>
            <NameIn optional value={role.agentName ?? ""} placeholder={t("role.drawName")} save={(agentName) => patch({ agentName })} />
          </Line>
          <Line label={t("role.agent")}>
            <Choose
              label={t("role.agent")}
              value={role.agent}
              options={kinds.map((k) => ({ value: k, label: kindName(k) }))}
              onChange={(agent) => {
                if (agent !== role.agent) void patch({ agent: agent as Agent });
              }}
              className="h-9 max-w-64 text-[15px]"
            />
          </Line>
          {/* Its effort as a start of it runs at (useRuns): its own, else the level last picked for its model. */}
          <Picks
            agent={role.agent}
            model={role.model ?? ""}
            effort={role.effort || pickedEffort(asked, role.model ?? "")}
            loose={!role.effort}
            preset={role.preset ?? ""}
            attach={role.attach ?? ""}
            node={node}
            set={pick}
          />
          <ColourPick value={role.color ?? ""} set={(color) => void patch({ color })} />
          <FacePick
            big
            label={t("profile.avatar")}
            preview={
              <span className="grid size-7 place-items-center overflow-hidden rounded-face bg-paper shadow-[0_0_0_0.5px_var(--edge)]">
                {role.avatar ? <img src={role.avatar} alt="" className="size-full object-cover" /> : <Logo agent={role.agent} size={16} />}
              </span>
            }
            set={(avatar) => patch({ avatar })}
            upload={upload}
          />
          <Unfold open={!!picture}>
            {picture && (
              <div className="flex justify-center py-2">
                <Crop
                  src={picture}
                  onCancel={drop}
                  onDone={(b) =>
                    void asDataURL(b)
                      .then((avatar) => patch({ avatar }))
                      .then((ok) => ok && drop())
                  }
                />
              </div>
            )}
          </Unfold>
          <Part>{t("profile.persona")}</Part>
          <PersonaEditor value={role.persona} save={(p) => patch({ persona: p }).then((ok) => ok || Promise.reject(new Error(t("err.action"))))} />
          <div className="h-3" />
          <Line label={t("role.used")}>
            <span>{ago(role.used, now)}</span>
          </Line>
          <SureFoot label={t("role.delete")} sure={t("role.deleteSure")} run={() => void remove()} />
        </>
      )}
    </Page>
  );
}

/** A name for a new role of agent no role has (any case): its agent's name ("Claude"; spaces as
 *  -, else its id), then -2, -3… as the server names one kept from a session (freeRoleName).
 *  Exported for its test. */
export function freeName(agent: Agent, roles: Pick<Role, "name">[]): string {
  const named = agentName(agent).trim().replace(/\s+/g, "-");
  const base = validNick(named) ? named : agent;
  const taken = (n: string) => roles.some((r) => r.name.toLowerCase() === n.toLowerCase());
  let out = base;
  for (let k = 2; taken(out); k++) out = `${base}-${k}`;
  return out;
}

/** A new role of a kind: its name (filled in, freeName), its kind (one this Iridium has), its
 *  model (the agent's default ticked) and effort, its colour, its 设定 written or a host's taken
 *  (its name where none is changed); 创建 makes it and opens it whole. */
function Maker({ first, roles, kinds, kindName, node }: { first: Agent; roles: Role[]; kinds: Agent[]; kindName: (k: Agent) => string; node?: string }) {
  const qc = useQueryClient();
  const phone = useMedia(PHONE);
  const at: At = node ? { node } : HERE;
  const lists = roleListsFor(node);
  const [agent, setAgent] = useState<Agent>(kinds.includes(first) ? first : (kinds[0] ?? first));
  // The name filled in till one is typed: another kind's as the kind changes.
  const [typed, setTyped] = useState<string | null>(null);
  const name = typed ?? freeName(agent, roles);
  // What it starts with (useDraft's Draft): the agent's own till one is picked.
  const [draft, setDraft] = useState<Draft>({});
  const { model = "", effort = "", preset = "", attach = "" } = draft;
  const [color, setColor] = useState("");
  const [preferred, setPreferred] = useState("");
  const [persona, setPersona] = useState("");
  const [busy, setBusy] = useState(false);
  const asked = useQuery(choicesQ(agent, at)).data;
  const runs = useRuns({ agent, model, effort, preset, attach, node });
  const bad = name.trim() !== "" && !validNick(name.trim());
  const ok = kinds.includes(agent) && name.trim() !== "" && !bad && (!preferred.trim() || validNick(preferred.trim())) && !busy;
  const take = (p: HostPersona) => {
    setPersona(p.text.slice(0, PersonaMax));
    if (typed === null && validNick(p.name)) setTyped(p.name);
  };
  const create = async () => {
    if (!ok) return;
    setBusy(true);
    try {
      const level = draftEffort(asked, model, effort);
      const body = {
        name: name.trim(),
        agent,
        ...(preferred.trim() && { agentName: preferred.trim() }),
        ...(model && { model }),
        ...(level && { effort: level }),
        ...(preset && { preset }),
        ...(attach && { attach }),
        ...(color && { color }),
        ...(persona.trim() ? { persona: persona.trim() } : {}),
      };
      const r = await (node ? api.newRole(body, node) : api.newRole(body));
      qc.setQueriesData<Role[]>(lists, (old) => (old ? [...old.filter((x) => x.id !== r.id), r] : old));
      showRole(r.id);
    } catch (e) {
      toast(t("err.action"), { error: true, description: refused(e) });
      setBusy(false);
    }
  };
  // Its face is its agent's mark till one is given: its colour the mark's.
  const tint = cardTint(BRAND[agent] ?? 250, color);
  return (
    <Page
      card={
        <div className={cn(PAPER, "p-4")}>
          <RoleCard big name={name.trim() || t("role.new")} faint={!name.trim()} agent={agent} tint={tint} runs={runs} intro={introOf(persona)} />
        </div>
      }
      head={
        <Head tint={tint} agent={agent}>
          {/* Its agent the line under it chooses. */}
          <NameIn title value={name} onChange={setTyped} enter={() => void create()} placeholder={t("role.name")} />
        </Head>
      }
    >
      {/* Typed into at once with a keyboard; a touch screen's keyboard not brought up (docs/前端设计规范.md "打开表单不弹输入法"). */}
      {!phone && (
        <Line label={t("role.name")}>
          <NameIn value={name} onChange={setTyped} enter={() => void create()} autoFocus={fine()} placeholder={t("role.name")} />
        </Line>
      )}
      <Line label={t("role.agentName")}>
        <NameIn optional value={preferred} placeholder={t("role.drawName")} onChange={setPreferred} enter={() => void create()} />
      </Line>
      <Line label={t("role.agent")}>
        <Choose
          label={t("role.agent")}
          value={agent}
          onChange={(a) => (setAgent(a as Agent), setDraft({}))}
          options={kinds.map((k) => ({ value: k, label: kindName(k) }))}
          className="h-9 max-w-64 text-[15px]"
        />
      </Line>
      {/* The effort shown as a start of it would run at: the one picked, else the level last picked for its model. */}
      <Picks
        agent={agent}
        model={model}
        effort={effort || pickedEffort(asked, model)}
        loose={!effort}
        preset={preset}
        attach={attach}
        node={node}
        set={(p) => setDraft((d) => ({ ...d, ...p, ...(p.model !== undefined ? { effort: draftEffort(asked, p.model, d.effort ?? "") } : {}) }))}
      />
      <ColourPick value={color} set={setColor} />
      <Part>
        {t("profile.persona")}
        <span className="min-w-0 flex-1 truncate text-xs text-ink-3">{t("profile.personaHint")}</span>
        <span className={cn("text-xs tabular-nums", [...persona].length > PersonaMax ? "text-err" : "text-ink-3")}>{`${[...persona].length}/${PersonaMax}`}</span>
      </Part>
      <textarea
        aria-label={t("profile.persona")}
        value={persona}
        maxLength={PersonaMax}
        onChange={(e) => setPersona(e.target.value)}
        className="no-ring no-bar h-56 w-full min-w-0 resize-none overflow-y-auto rounded-md g-field px-3 py-2.5 text-sm leading-6 placeholder:text-ink-3"
      />
      {!node && <HostPersonas take={take} />}
      <div className="mt-auto flex justify-end pt-6">
        <MainKey busy={busy} disabled={!ok} onClick={() => void create()} className="h-9 px-4 text-[15px]">
          {t("role.create")}
        </MainKey>
      </div>
    </Page>
  );
}
