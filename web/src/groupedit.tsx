import { useEffect, useRef, useState, type FormEvent } from "react";
import { api } from "./api/client";
import { Frame } from "./chat/channel/edit";
import { DirectoryRow } from "./directory";
import type { CardGroup } from "./groupcard";
import { createGroup, groupWhy, refreshGroup } from "./guilds";
import { t } from "./i18n";
import { Crop } from "./profile";
import { toast } from "./toast";
import { AvatarKey, cn, fine } from "./ui";

/** A new group and a card being edited share a draft, including the cropped picture. */
export function GroupEdit({ group, done, back }: { group?: CardGroup; done: () => void; back?: () => void }) {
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
  if (picture)
    return (
      <div className="g-slide face-c">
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
  return (
    <Frame title={t(group ? "group.edit" : "group.new")} back={back}>
      <form onSubmit={save} className="flex min-w-0 flex-col gap-2 pt-1">
        <div className="face-c flex items-center gap-3">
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
          <AvatarKey label={t("profile.avatarChange")} name={name || t("group.new")} src={src} size={48} onClick={() => file.current?.click()} />
          <label className="flex min-w-0 flex-1 flex-col gap-1 text-xs text-ink-3">
            {t("group.name")}
            <input
              ref={field}
              autoFocus={!group && fine()}
              required
              maxLength={80}
              className="no-ring g-field h-9 min-w-0 rounded-md px-2 text-base text-ink pointer-coarse:h-11"
              value={name}
              onChange={(e) => (setName(e.target.value), setError(""))}
            />
          </label>
        </div>
        {src && (
          <button
            className="g-press -mx-1.5 min-h-7 self-start rounded-md px-1.5 text-xs text-ink-3 hover:g-picked pointer-coarse:min-h-11"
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
