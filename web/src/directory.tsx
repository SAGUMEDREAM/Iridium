import { Popover } from "@base-ui/react/popover";
import { Folder, FolderOpen, Unlink } from "lucide-react";
import { useId, useState } from "react";
import { api, queryClient } from "./api/client";
import { useQuery } from "./api/query";
import { Choose } from "./choose";
import { foldersQ, useHostAccess } from "./data";
import { t } from "./i18n";
import { isFar } from "./node";
import { change } from "./pending";
import { ahead } from "./prefetch";
import { useListRow, useSession } from "./store";
import { errText } from "./toast";
import { cn, IconKey, PopSurface, tilde } from "./ui";

const key = "g-press flex min-h-8 min-w-0 items-center gap-1.5 rounded-md text-sm hover:g-picked pointer-coarse:min-h-11";
const warm = (path: string) => void queryClient.prefetchQuery(foldersQ(path || "~"));

/** Browse locally. Navigation is a draft until the person picks a folder. */
function DirectoryPicker({ path, pick }: { path: string; pick: (path: string) => Promise<void> }) {
  const [dir, visit] = useState(path || "~");
  const [typed, setTyped] = useState(dir);
  const [error, fail] = useState("");
  const [busy, setBusy] = useState(false);
  const q = useQuery({ ...foldersQ(dir), meta: { inside: true } });
  const f = q.data;
  const prefix = f?.path.replace(/\/?$/, "/");
  const options = [
    ...(f?.parent ? [{ value: f.parent, label: t("group.up") }] : []),
    ...(f?.folders ?? []).map((name) => ({ value: prefix + name, label: name })),
  ];
  const go = (next: string) => {
    fail("");
    setTyped(next);
    visit(next);
  };
  const choose = async () => {
    const value = typed.trim();
    if (busy || !value) return;
    setBusy(true);
    try {
      const folder = await queryClient.fetchQuery(foldersQ(value));
      await pick(folder.path);
    } catch (e) {
      fail(errText(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="g-slide grid min-w-0 gap-2 py-1.5">
      <input
        aria-label={t("pick.typePath")}
        autoCorrect="off"
        autoCapitalize="none"
        spellCheck={false}
        className="g-field no-ring h-9 min-w-0 rounded-md px-2 text-base pointer-coarse:h-11"
        disabled={busy}
        value={typed}
        onChange={(e) => (setTyped(e.target.value), fail(""))}
        onKeyDown={(e) => {
          if (e.key === "Enter" && !e.nativeEvent.isComposing) {
            e.preventDefault();
            e.stopPropagation();
            if (typed.trim()) go(typed.trim());
          }
        }}
      />
      <div className="flex items-center justify-between gap-2">
        <Choose
          label={t("group.browse")}
          value=""
          options={[{ value: "", label: t("group.browse"), disabled: true }, ...options]}
          disabled={!options.length || busy}
          onChange={go}
          className="min-w-0 flex-1 pointer-coarse:h-11"
        />
        <button type="button" className={cn(key, "shrink-0 px-2 font-medium")} disabled={busy || !typed.trim()} onClick={() => void choose()}>
          {t("pick.choose")}
        </button>
      </div>
      {(error || q.error) && (
        <p role="alert" className="m-0 text-xs text-err [overflow-wrap:anywhere]">
          {error || errText(q.error)}
        </p>
      )}
    </div>
  );
}

/** A group can drop the binding. A channel or agent always has a working directory. */
export function DirectoryRow({ path, save, unbind, chip, disabled, note }: { path: string; save: (dir: string) => Promise<void>; unbind?: () => void; chip?: "hand" | "invite"; disabled?: boolean; note?: string }) {
  const [open, setOpen] = useState(false);
  const id = useId();
  const label = unbind ? t(path ? "group.rebind" : "group.bind") : t("group.cwd");
  const isOpen = open && !disabled;
  const pick = async (next: string) => {
    await save(next);
    setOpen(false);
  };
  const shown = note || (path ? tilde(path) : "");
  const trigger = (
    <button
      type="button"
      disabled={disabled}
      aria-label={shown ? label + " · " + shown : label}
      className={cn(
        key,
        "text-ink-2 transition-opacity duration-(--dur-2)",
        chip === "hand"
          ? "h-8 min-h-8 max-w-full rounded-full px-2.5 text-xs pointer-coarse:min-h-8"
          : chip
            ? "max-w-full rounded-full px-2 text-xs"
            : "-mx-1.5 flex-1 px-1.5",
        isOpen && "g-picked",
        disabled && "pointer-events-none opacity-45",
      )}
      {...ahead(() => !disabled && warm(path))}
      {...(chip !== "hand" && { "aria-expanded": isOpen, "aria-controls": id, onClick: () => !disabled && setOpen(!open) })}
    >
      {isOpen ? <FolderOpen aria-hidden size={15} className="shrink-0" /> : <Folder aria-hidden size={15} className="shrink-0" />}
      {!chip && <span className="shrink-0">{label}</span>}
      {shown && (
        <span dir="auto" className={cn("min-w-0 truncate text-ink-3", !chip && "ml-auto")}>
          {shown}
        </span>
      )}
    </button>
  );
  if (chip === "hand")
    return (
      <Popover.Root open={isOpen} onOpenChange={(next) => !disabled && setOpen(next)}>
        <Popover.Trigger render={trigger} />
        <PopSurface side="top" align="center" sideOffset={8} className="w-[min(300px,calc(100vw-16px))] p-3">
          <DirectoryPicker path={path} pick={pick} />
        </PopSurface>
      </Popover.Root>
    );
  return (
    <div className="min-w-0 py-1">
      <div className="flex min-w-0 items-center gap-1.5">
        {trigger}
        {unbind && path && (
          <IconKey label={t("group.unbind")} className="size-8 pointer-coarse:size-11" onClick={() => (setOpen(false), unbind())}>
            <Unlink size={15} />
          </IconKey>
        )}
      </div>
      <div id={id}>{isOpen && <DirectoryPicker path={path} pick={pick} />}</div>
    </div>
  );
}

export function WorkingDirectory({ id, agent, chip, disabled, note }: { id: string; agent?: boolean; chip?: "hand" | "invite"; disabled?: boolean; note?: string }) {
  const full = useHostAccess();
  const row = useListRow(id);
  const state = useSession(id);
  const session = row ?? state;
  if (!full || !session || isFar(id) || session.node || session.computer || (agent && !session.hosted)) return null;
  const save = async (cwd: string) => {
    const path = await api.place(undefined, cwd);
    await change(id, { cwd }, () => (agent ? api.patch(id, { cwd: path }, false) : api.patchChannel(id, { cwd: path })));
    for (const channel of agent ? session.in ?? [] : [id]) void queryClient.invalidateQueries({ queryKey: ["members", channel] });
  };
  return <DirectoryRow path={session.cwd || "~/Iridium"} save={save} chip={chip} disabled={disabled} note={note} />;
}
