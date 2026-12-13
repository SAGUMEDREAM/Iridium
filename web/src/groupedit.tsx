import { Camera, ChevronRight, Folder, FolderOpen, X } from "lucide-react";
import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import { api, queryClient } from "./api/client";
import { useQuery } from "./api/query";
import { Frame } from "./chat/channel/edit";
import { foldersQ } from "./data";
import { DirectoryRow } from "./directory";
import type { CardGroup } from "./groupcard";
import { createGroup, groupWhy, refreshGroup } from "./guilds";
import { t } from "./i18n";
import { Crop } from "./profile";
import { errText, toast } from "./toast";
import { ahead } from "./prefetch";
import { cn, fine, IconKey, tilde } from "./ui";

/** Group avatar button: shows the custom image when set, otherwise a clean Folder icon
 *  (never a fallback character like "新") on both desktop and mobile. */
function GroupFaceKey({
  src,
  size,
  onClick,
  badge,
}: {
  src?: string;
  size: number;
  onClick: () => void;
  badge?: boolean;
}) {
  return (
    <button
      type="button"
      aria-label={t("profile.avatarChange")}
      onClick={onClick}
      data-group-face={src ? "image" : "folder"}
      style={{ width: size, height: size }}
      className="g-press group relative grid shrink-0 place-items-center rounded-full bg-fill text-ink-2 ring-1 ring-edge outline-none transition-colors duration-(--dur-1) hover:g-picked hover:text-ink focus-visible:ring-2 focus-visible:ring-ink/25"
    >
      {src ? (
        <img src={src} alt="" className="size-full rounded-full object-cover" />
      ) : (
        <Folder size={Math.round(size * 0.44)} strokeWidth={1.7} aria-hidden="true" />
      )}
      {badge && (
        <span
          aria-hidden="true"
          className="absolute -right-0.5 -bottom-0.5 grid size-6 place-items-center rounded-full bg-paper text-ink-2 shadow-xs ring-1 ring-edge"
        >
          <Camera size={12} strokeWidth={1.9} />
        </span>
      )}
    </button>
  );
}

/** Touch-friendly local folder picker rendered inside the mobile Create Group page. */
function MobileDirectorySection({
  path,
  onPick,
  onClear,
}: {
  path: string;
  onPick: (next: string) => void;
  onClear: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [dir, visit] = useState(path || "~");
  const [typed, setTyped] = useState(path || "~");
  const [error, fail] = useState("");
  const [busy, setBusy] = useState(false);
  const id = useId();
  const q = useQuery({ ...foldersQ(dir), enabled: open, meta: { inside: true } });
  const f = q.data;
  const prefix = f?.path.replace(/\/?$/, "/") ?? "";
  const label = t(path ? "group.rebind" : "group.bind");

  const warm = () => void queryClient.prefetchQuery(foldersQ(path || "~"));
  const go = (next: string) => {
    fail("");
    setTyped(next);
    visit(next);
  };
  const choose = async (target = typed.trim()) => {
    if (busy || !target) return;
    setBusy(true);
    try {
      const folder = await queryClient.fetchQuery(foldersQ(target));
      onPick(folder.path);
      setTyped(folder.path);
      visit(folder.path);
      setOpen(false);
    } catch (e) {
      fail(errText(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="overflow-hidden rounded-2xl bg-fill/55 ring-1 ring-edge/70">
      <div className="flex min-h-12 items-center gap-2 px-3.5 py-2">
        <button
          type="button"
          aria-label={path ? `${label} · ${path}` : label}
          aria-expanded={open}
          aria-controls={id}
          {...ahead(warm)}
          onClick={() => {
            if (!open) {
              const start = path || "~";
              visit(start);
              setTyped(start);
              fail("");
            }
            setOpen((v) => !v);
          }}
          className="g-press flex min-w-0 flex-1 items-center gap-2.5 text-left outline-none"
        >
          <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-paper text-ink-2 ring-1 ring-edge/80">
            {open ? <FolderOpen size={16} aria-hidden="true" /> : <Folder size={16} aria-hidden="true" />}
          </span>
          <span className="flex min-w-0 flex-1 flex-col">
            <span className="text-sm font-medium text-ink">{label}</span>
            <span dir="auto" className="truncate text-xs text-ink-3">
              {path ? tilde(path) : "~/Iridium"}
            </span>
          </span>
          <ChevronRight
            size={15}
            aria-hidden="true"
            className={cn("shrink-0 text-ink-3 transition-transform duration-(--dur-1)", open && "rotate-90")}
          />
        </button>
        {path && (
          <IconKey label={t("group.unbind")} onClick={onClear}>
            <X size={15} />
          </IconKey>
        )}
      </div>

      {open && (
        <div id={id} className="g-slide flex flex-col gap-2.5 border-t border-edge/70 px-3.5 py-3">
          <div className="flex items-center gap-2">
            <input
              aria-label={t("pick.typePath")}
              autoCorrect="off"
              autoCapitalize="none"
              spellCheck={false}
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
              className="g-field no-ring h-11 min-w-0 flex-1 rounded-xl bg-paper px-3 text-md text-ink"
            />
            <button
              type="button"
              disabled={busy || !typed.trim()}
              onClick={() => void choose()}
              className="g-press h-11 shrink-0 rounded-xl bg-ink px-4 text-sm font-medium text-on-ink disabled:opacity-40"
            >
              {t("pick.choose")}
            </button>
          </div>
          <div className="no-bar flex max-h-[min(360px,45dvh)] min-h-44 flex-col gap-0.5 overflow-y-auto rounded-xl bg-paper p-1.5 ring-1 ring-edge/70">
            {f?.parent && (
              <button
                type="button"
                onClick={() => go(f.parent!)}
                className="g-press flex min-h-11 items-center gap-2.5 rounded-lg px-2.5 text-left text-base text-ink-2 hover:g-picked"
              >
                <FolderOpen size={16} aria-hidden="true" className="shrink-0 text-ink-3" />
                <span className="truncate">{t("group.up")}</span>
              </button>
            )}
            {(f?.folders ?? []).map((name) => {
              const next = prefix + name;
              return (
                <button
                  key={next}
                  type="button"
                  onClick={() => go(next)}
                  className="g-press flex min-h-11 items-center gap-2.5 rounded-lg px-2.5 text-left text-base text-ink hover:g-picked"
                >
                  <Folder size={16} aria-hidden="true" className="shrink-0 text-ink-3" />
                  <span className="min-w-0 flex-1 truncate">{name}</span>
                  <ChevronRight size={15} aria-hidden="true" className="shrink-0 text-ink-4" />
                </button>
              );
            })}
            {!q.isPending && !f?.parent && !(f?.folders?.length) && (
              <p className="m-0 px-2.5 py-2 text-xs text-ink-3">{tilde(f?.path ?? dir)}</p>
            )}
          </div>
          {(error || q.error) && (
            <p role="alert" className="m-0 text-xs text-err [overflow-wrap:anywhere]">
              {error || errText(q.error)}
            </p>
          )}
        </div>
      )}
    </div>
  );
}

/** A new group and a card being edited share a draft, including the cropped picture. */
export function GroupEdit({
  group,
  done,
  back,
  mobile = false,
}: {
  group?: CardGroup;
  done: () => void;
  back?: () => void;
  mobile?: boolean;
}) {
  const [name, setName] = useState(group?.name ?? "");
  const [dir, setDir] = useState(group?.root ?? "");
  const [image, setImage] = useState<Blob | null>();
  const [preview, setPreview] = useState<string>();
  const [picture, setPicture] = useState<string>();
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const file = useRef<HTMLInputElement>(null);
  const field = useRef<HTMLInputElement>(null);
  useEffect(
    () => () => {
      if (picture) URL.revokeObjectURL(picture);
    },
    [picture],
  );
  useEffect(() => {
    const url = image && URL.createObjectURL(image);
    setPreview(url || undefined);
    return () => {
      if (url) URL.revokeObjectURL(url);
    };
  }, [image]);
  const src = image === undefined ? group?.avatar : preview;
  const save = async (e: FormEvent) => {
    e.preventDefault();
    if (saving) return;
    const title = name.trim();
    if (!title) {
      setError(t("group.required"));
      field.current?.focus();
      return;
    }
    setSaving(true);
    setError("");
    try {
      const path = dir === group?.root ? undefined : dir ? await api.place(undefined, dir) : "";
      const g = group ?? (await createGroup({ name: title, ...(path ? { path } : {}) }));
      if (group && (title !== group.name || path !== undefined)) {
        await api.patchGuild(g.id, { ...(title !== group.name ? { name: title } : {}), path });
      }
      if (image !== undefined && (image || group?.avatar)) {
        try {
          await api.guildAvatar(g.id, image);
        } catch (err) {
          if (group) throw err;
          toast(t("group.pictureFailed"), { error: true, description: groupWhy(err) });
        }
      }
      done();
      if (group || image) void refreshGroup(g.id).catch((err) => toast(t("err.action"), { error: true, description: groupWhy(err) }));
    } catch (err) {
      setError(groupWhy(err));
      setSaving(false);
    }
  };

  if (picture) {
    return (
      <div className={cn("g-slide face-c", mobile && "flex min-h-0 flex-1 flex-col justify-center px-4 py-3")}>
        <Crop
          src={picture}
          onCancel={() => setPicture(undefined)}
          onDone={(blob) => {
            setImage(blob);
            setPicture(undefined);
          }}
        />
      </div>
    );
  }

  const fileInput = (
    <input
      hidden
      ref={file}
      type="file"
      accept="image/png,image/jpeg,image/webp"
      onChange={(e) => {
        const f = e.target.files?.[0];
        e.target.value = "";
        if (f) setPicture(URL.createObjectURL(f));
      }}
    />
  );

  if (mobile) {
    return (
      <form onSubmit={save} data-group-mobile="" className="flex min-h-0 flex-1 flex-col">
        {fileInput}
        <header className="flex shrink-0 items-center px-4 pt-1 pb-2 pr-12">
          <h2 className="m-0 text-md font-semibold text-ink">{t(group ? "group.edit" : "group.new")}</h2>
        </header>
        <div className="no-bar flex min-h-0 flex-1 flex-col gap-3.5 overflow-y-auto px-4 pt-1 pb-4">
          <div className="flex flex-col items-center gap-3 rounded-2xl bg-fill/55 px-4 py-5 ring-1 ring-edge/70">
            <GroupFaceKey src={src} size={64} badge onClick={() => file.current?.click()} />
            {src && (
              <button
                type="button"
                onClick={() => setImage(null)}
                className="g-press rounded-full px-3 py-1 text-xs text-ink-3 hover:g-picked hover:text-ink"
              >
                {t("group.removeFace")}
              </button>
            )}
            <label className="flex w-full flex-col gap-1.5 text-xs text-ink-3">
              <span>{t("group.name")}</span>
              <input
                ref={field}
                required
                maxLength={80}
                placeholder={t("group.name")}
                className="no-ring g-field h-11 w-full rounded-xl bg-paper px-3.5 text-md text-ink placeholder:text-ink-4"
                value={name}
                onChange={(e) => {
                  setName(e.target.value);
                  setError("");
                }}
              />
            </label>
          </div>

          {!group?.m && (
            <MobileDirectorySection
              path={dir}
              onPick={(next) => setDir(next)}
              onClear={() => setDir("")}
            />
          )}

          {error && (
            <p className="m-0 px-1 text-xs text-err [overflow-wrap:anywhere]" role="alert">
              {error}
            </p>
          )}
        </div>

        <div className="shrink-0 px-4 pt-2 pb-3">
          <button
            disabled={saving}
            type="submit"
            className={cn(
              "g-press min-h-11 w-full rounded-xl bg-ink px-4 text-base font-medium text-on-ink",
              saving && "opacity-50",
            )}
          >
            {t(group ? "group.save" : "group.create")}
          </button>
        </div>
      </form>
    );
  }

  return (
    <Frame title={t(group ? "group.edit" : "group.new")} back={back}>
      <form onSubmit={save} className="flex min-w-0 flex-col gap-2 pt-1">
        <div className="face-c flex items-center gap-3">
          {fileInput}
          <GroupFaceKey src={src} size={48} onClick={() => file.current?.click()} />
          <label className="flex min-w-0 flex-1 flex-col gap-1 text-xs text-ink-3">
            {t("group.name")}
            <input
              ref={field}
              autoFocus={!group && fine()}
              required
              maxLength={80}
              className="no-ring g-field h-9 w-full rounded-md px-2.5 text-base text-ink pointer-coarse:h-11 pointer-coarse:text-md"
              value={name}
              onChange={(e) => {
                setName(e.target.value);
                setError("");
              }}
            />
          </label>
        </div>
        {src && (
          <button
            className="g-press self-start rounded-md px-1.5 py-1 text-xs text-ink-3 hover:g-picked pointer-coarse:min-h-11"
            type="button"
            onClick={() => setImage(null)}
          >
            {t("group.removeFace")}
          </button>
        )}
        {!group?.m && <DirectoryRow path={dir} save={async (path) => setDir(path)} unbind={() => setDir("")} />}
        {error && (
          <p className="m-0 text-xs text-err [overflow-wrap:anywhere]" role="alert">
            {error}
          </p>
        )}
        <button
          disabled={saving}
          type="submit"
          className={cn("g-press min-h-9 self-end rounded-lg bg-ink px-4 text-sm font-medium text-on-ink pointer-coarse:min-h-11", saving && "opacity-50")}
        >
          {t(group ? "group.save" : "group.create")}
        </button>
      </form>
    </Frame>
  );
}
