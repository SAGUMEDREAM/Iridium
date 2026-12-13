import { ChevronRight, Folder, FolderOpen, Unlink } from "lucide-react";
import { useId, useState } from "react";
import { api, queryClient } from "./api/client";
import { useQuery } from "./api/query";
import { foldersQ, useHostAccess } from "./data";
import { t } from "./i18n";
import { isFar } from "./node";
import { change } from "./pending";
import { ahead } from "./prefetch";
import { useListRow, useSession } from "./store";
import { errText } from "./toast";
import { cn, IconKey, tilde } from "./ui";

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
  const prefix = f?.path.replace(/\/?$/, "/") ?? "";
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
    <div className="g-slide flex min-w-0 flex-col gap-2 py-1.5">
      <div className="flex items-center gap-1.5">
        <input
          aria-label={t("pick.typePath")}
          autoCorrect="off"
          autoCapitalize="none"
          spellCheck={false}
          className="g-field no-ring h-9 min-w-0 flex-1 rounded-md px-2.5 text-base pointer-coarse:h-11"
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
        <button type="button" className={cn(key, "h-9 shrink-0 rounded-md bg-ink px-3 font-medium text-on-ink hover:bg-ink/85 disabled:opacity-40 pointer-coarse:h-11")} disabled={busy || !typed.trim()} onClick={() => void choose()}>
          {t("pick.choose")}
        </button>
      </div>
      <div className="no-bar flex max-h-60 min-h-24 flex-col gap-0.5 overflow-y-auto rounded-lg bg-fill/55 p-1 ring-1 ring-edge/70">
        {f?.parent && (
          <button
            type="button"
            disabled={busy}
            onClick={() => go(f.parent!)}
            className="g-press flex min-h-8 items-center gap-2 rounded-md px-2 text-left text-sm text-ink-2 hover:g-picked pointer-coarse:min-h-10"
          >
            <FolderOpen size={15} aria-hidden className="shrink-0 text-ink-3" />
            <span className="truncate">{t("group.up")}</span>
          </button>
        )}
        {(f?.folders ?? []).map((name) => {
          const next = prefix + name;
          return (
            <button
              key={next}
              type="button"
              disabled={busy}
              onClick={() => go(next)}
              className="g-press flex min-h-8 items-center gap-2 rounded-md px-2 text-left text-sm text-ink hover:g-picked pointer-coarse:min-h-10"
            >
              <Folder size={15} aria-hidden className="shrink-0 text-ink-3" />
              <span className="min-w-0 flex-1 truncate">{name}</span>
              <ChevronRight size={14} aria-hidden className="shrink-0 text-ink-4" />
            </button>
          );
        })}
        {!q.isPending && !f?.parent && !(f?.folders?.length) && (
          <p className="m-0 px-2 py-1.5 text-xs text-ink-3">{tilde(f?.path ?? dir)}</p>
        )}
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
export function DirectoryRow({ path, save, unbind }: { path: string; save: (dir: string) => Promise<void>; unbind?: () => void }) {
  const [open, setOpen] = useState(false);
  const id = useId();
  const label = unbind ? t(path ? "group.rebind" : "group.bind") : t("group.cwd");
  const pick = async (next: string) => {
    await save(next);
    setOpen(false);
  };
  const trigger = (
    <button
      type="button"
      aria-label={path ? label + " · " + path : label}
      className={cn(key, "-mx-1.5 flex-1 px-1.5 text-ink-2", open && "g-picked")}
      {...ahead(() => warm(path))}
      aria-expanded={open}
      aria-controls={id}
      onClick={() => setOpen(!open)}
    >
      {open ? <FolderOpen aria-hidden size={15} /> : <Folder aria-hidden size={15} />}
      <span className="shrink-0">{label}</span>
      {path && (
        <span dir="auto" className="ml-auto min-w-0 truncate text-ink-3">
          {tilde(path)}
        </span>
      )}
    </button>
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
      <div id={id}>{open && <DirectoryPicker path={path} pick={pick} />}</div>
    </div>
  );
}

export function WorkingDirectory({ id, agent }: { id: string; agent?: boolean }) {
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
  return <DirectoryRow path={session.cwd || "~/Iridium"} save={save} />;
}
