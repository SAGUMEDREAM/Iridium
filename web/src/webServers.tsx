import { isMyNeed } from "./sideNeeds";
import { Popover } from "@base-ui/react/popover";
import { useQuery } from "./api/query";
import { ArrowDown, ArrowUp, Bookmark, Check, ChevronLeft, Pencil, Plus, Server, Trash2 } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import type { Side } from "./api/types.gen";
import { useLang, t } from "./i18n";
import { inApp } from "./irapp";
import { listServers, prefixFor, serverID, serversPath, type WebServer } from "./serverScope";
import { useCarried, useLink } from "./store";
import { OP } from "./stream";
import { PopSurface, Tip } from "./ui";

type Challenge = { url: string; code: string; number: number };
const button = "g-press flex shrink-0 min-h-9 min-w-9 items-center justify-center gap-2 rounded-lg px-2 text-sm hover:g-picked pointer-coarse:min-h-11";
const field = "min-h-10 w-full rounded-lg bg-fill-2 px-3 text-base outline-none";
const home = { id: "", origin: location.origin, name: "", label: location.host, node: "" };

function switchTo(id: string, channel?: string) {
  location.assign((id ? "/?server=" + id : "/") + (channel ? "#/s/" + encodeURIComponent(channel) : "#/"));
}

async function command(action: string, data: object) {
  const r = await fetch(serversPath, {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-Iridium-Servers": "1" },
    body: JSON.stringify({ action, ...data }),
  });
  if (!r.ok) throw new Error(String(r.status));
  return r.json();
}

// The desktop rail's lightweight subscription. Do not put another node's
// carried state into this page's session store.
function useSide(id: string) {
  const own = useCarried<Side>("side");
  const link = useLink();
  const [side, set] = useState<Side>();
  useEffect(() => {
    if (id === serverID) return;
    let ws: WebSocket;
    let retry: ReturnType<typeof setTimeout>;
    let ping: ReturnType<typeof setInterval>;
    let stopped = false;
    let alive = true;
    function connect() {
      ws = new WebSocket((location.protocol === "https:" ? "wss://" : "ws://") + location.host + prefixFor(id) + "/v1/events");
      ws.onopen = () => {
        ws.send(JSON.stringify({ op: OP.identify, body: { _watch: ["side"] } }));
        alive = true;
        ping = setInterval(() => {
          if (!alive) return ws.close();
          alive = false;
          if (ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ op: OP.ping }));
        }, 15000);
      };
      ws.onmessage = (e) => {
        alive = true;
        const m = JSON.parse(e.data);
        if (m.op === OP.state && m.body?.data?.key === "side") set(m.body.data.value);
      };
      ws.onclose = () => {
        set(undefined);
        clearInterval(ping);
        if (!stopped) retry = setTimeout(connect, 5000);
      };
    }
    connect();
    return () => {
      stopped = true;
      clearInterval(ping);
      clearTimeout(retry);
      ws.onopen = ws.onmessage = ws.onclose = null;
      ws.close();
    };
  }, [id]);
  return id === serverID ? (link.live ? own : undefined) : side;
}

function Monitor({ id, update }: { id: string; update: (id: string, side?: Side | null) => void }) {
  const side = useSide(id);
  useEffect(() => update(id, side), [id, side, update]);
  return null;
}

const needs = (side?: Side | null) => (side?.asks ?? 0) + (side?.needs ?? []).filter(isMyNeed).length;

function ServerRow({ server: s, edit, side }: { server: WebServer; edit: () => void; side?: Side | null }) {
  const zh = useLang() === "zh";
  const [favs, show] = useState(false);
  const asks = needs(side);
  const unread = [...(side?.done ?? []), ...(side?.unread ?? []), ...(side?.needs ?? [])].reduce((n, r) => n + (r.unread ?? 0), 0);
  const running = side?.running?.length ?? 0;
  return <>
    <div className="flex items-center gap-1">
      <button className={button + " min-w-0 flex-1 justify-start text-left" + (s.id === serverID ? " g-picked" : "")} onClick={() => switchTo(s.id)}>
        <span className="min-w-0 flex-1">
          <span className="block truncate font-medium">{s.label || new URL(s.origin).host}</span>
          <span className="block truncate text-xs text-ink-3">{s.name} {side ? [
            asks && (zh ? "待办 " : "Inbox ") + asks,
            unread && (zh ? "未读 " : "Unread ") + unread,
            running && (zh ? "运行中 " : "Running ") + running,
          ].filter(Boolean).join(" · ") : (zh ? "未连接" : "Offline")}</span>
        </span>
        {s.id === serverID && <Check size={15} />}
      </button>
      {!!side?.favs?.length && <button className={button} aria-label={zh ? "收藏" : "Favorites"} onClick={() => show(!favs)}><Bookmark size={16} /></button>}
      {s.id && !s.desktop && <button className={button} aria-label={zh ? "编辑" : "Edit"} onClick={edit}><Pencil size={15} /></button>}
    </div>
    {favs && side?.favs?.map((r) => <button key={r.id} className={button + " w-full justify-start pl-5"} onClick={() => switchTo(s.id, r.id)}><span className="truncate">{r.title || r.id}</span></button>)}
  </>;
}

export function ServerKey({ dock = false }: { dock?: boolean }) {
  const zh = useLang() === "zh";
  const { data, refetch } = useQuery({ queryKey: ["web-servers"], queryFn: listServers, enabled: !inApp() && !!document.querySelector('meta[name=ir-servers]'), retry: false, staleTime: 30000 });
  const [open, toggle] = useState(() => new URLSearchParams(location.search).has("expired"));
  const [edit, select] = useState<WebServer>();
  const [label, rename] = useState("");
  const [address, change] = useState("");
  const [name, identify] = useState("");
  const [challenge, wait] = useState<Challenge>();
  const [error, fail] = useState("");
  const [busy, work] = useState(false);
  const [sure, confirm] = useState(false);
  const [sides, setSides] = useState<Record<string, Side | null | undefined>>({});
  const update = useCallback((id: string, side?: Side | null) => {
    setSides((prev) => prev[id] === side ? prev : { ...prev, [id]: side });
  }, []);
  const expired = new URLSearchParams(location.search).get("expired");
  function page(s?: WebServer) {
    select(s);
    change(s?.origin ?? "");
    rename(s?.label ?? "");
    identify("");
    wait(undefined);
    fail("");
    confirm(false);
  }
  useEffect(() => {
    if (!challenge) return;
    let stopped = false;
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      try {
        const result = await command("poll", { origin: new URL(challenge.url).origin, label });
        if (stopped) return;
        if (result.pending) timer = setTimeout(poll, 2000);
        else switchTo(result.id);
      } catch {
        if (!stopped) { wait(undefined); fail(zh ? "登录已失效" : "Login expired"); }
      }
    };
    timer = setTimeout(poll, 2000);
    return () => { stopped = true; clearTimeout(timer); };
  }, [challenge, label, zh]);

  async function act(action: string) {
    if (busy) return;
    work(true);
    fail("");
    try {
      if (action === "add") {
        const u = new URL(address.trim());
        if (u.protocol !== "https:" || u.username || u.password || (u.pathname !== "/" && u.pathname !== "/_ir/join")) throw new Error();
        const token = u.pathname === "/_ir/join" ? u.hash.slice(1).split("&")[0] : "";
        const result = await command(token ? "join" : "start", { origin: u.origin, token, name, label });
        if (token) switchTo(result.id);
        else wait(result);
      } else {
        await command(action, { id: edit?.id, label });
        if (action === "remove" && edit?.id === serverID) switchTo("");
        await refetch();
        page();
      }
    } catch (e) {
      fail(String(e).includes("403") ? (zh ? "服务器未获授权" : "Server not allowed") : (zh ? "地址、邀请或登录无效" : "Invalid address, invitation or login"));
    } finally { work(false); }
  }

  if (!Array.isArray(data) || inApp()) return null;
  const add = zh ? "添加服务器" : "Add server";
  const current = data.find((s) => s.id === serverID);
  const servers = [home, ...data];
  const targets = (document.querySelector<HTMLMetaElement>('meta[name=ir-servers]')?.content || "").split(",")
    .filter(origin => {
      try { return new URL(origin).protocol === "https:" && !data.some(s => s.origin === origin); }
      catch { return false; }
    });
  const pending = servers.reduce((n, s) => n + (s.id === serverID ? 0 : needs(sides[s.id])), 0);
  return <Popover.Root open={open} onOpenChange={(o) => { toggle(o); page(); }}>
    {servers.map((s) => <Monitor key={s.id} id={s.id} update={update} />)}
    <Tip label={t("app.servers")}>
      <Popover.Trigger aria-label={t("app.servers")} className="g-press relative flex h-9 min-w-9 items-center justify-center gap-1 rounded-lg px-2 text-ink-2 hover:g-picked data-popup-open:g-picked">
        <Server size={17} />
        {pending > 0 && <span className="absolute -right-1 -top-1 rounded-full bg-ink px-1 text-xs text-paper">{pending}</span>}
        {!dock && current && <span className="max-w-14 truncate text-xs">{current.label || new URL(current.origin).hostname}</span>}
      </Popover.Trigger>
    </Tip>
    <PopSurface side={dock ? "top" : "bottom"} align={dock ? "center" : "start"} positionerClassName="z-60" className="no-bar flex max-h-[min(70dvh,var(--available-height))] w-[min(340px,calc(100vw-16px))] flex-col gap-1 overflow-y-auto overscroll-contain p-2">
      {!edit ? <>
        {servers.map((s) => <ServerRow side={sides[s.id]} key={s.id} server={s} edit={() => page(s)} />)}
        {targets.map(origin => <button key={origin} className={button + " justify-start"} onClick={() => page({ ...home, origin, label: "" })}>
          <Plus size={16} /><span className="min-w-0 flex-1 truncate text-left">{new URL(origin).host}</span><span className="text-xs text-ink-3">{zh ? "登录" : "Sign in"}</span>
        </button>)}
        <button className={button} onClick={() => page({ ...home, origin: "", label: "" })}><Plus size={16} />{add}</button>
        {expired && <span className="text-center text-xs text-err">{zh ? "登录已过期" : "Login expired"}</span>}
      </> : <form className="flex flex-col gap-2" onSubmit={(e) => { e.preventDefault(); void act(edit.id ? "rename" : "add"); }}>
        <button className={button + " justify-start"} type="button" onClick={() => page()}><ChevronLeft size={16} />{edit.id ? new URL(edit.origin).host : add}</button>
        {challenge ? <a className={button} href={challenge.url} target="_blank" rel="noreferrer">{zh ? "验证登录" : "Verify sign-in"} · {challenge.code} · {challenge.number}</a> : <>
          {!edit.id && <>
            <input className={field} autoComplete="off" autoCapitalize="none" spellCheck={false} value={address} onChange={(e) => change(e.target.value)} placeholder={zh ? "服务器地址或邀请链接" : "Server URL or invite link"} required />
            {address.includes("/_ir/join") && <input className={field} placeholder={zh ? "登录名" : "Login name"} value={name} onChange={(e) => identify(e.target.value)} />}
          </>}
          <input className={field} placeholder={zh ? "备注" : "Label"} value={label} maxLength={32} onChange={(e) => rename(e.target.value)} />
          <div className="flex items-center gap-1">
            {edit.id && <>
              <button type="button" aria-label={zh ? "上移" : "Move up"} className={button} onClick={() => void act("up")}><ArrowUp size={16} /></button>
              <button type="button" aria-label={zh ? "下移" : "Move down"} className={button} onClick={() => void act("down")}><ArrowDown size={16} /></button>
              <button type="button" className={button} onClick={() => void act("add")}>{zh ? "重新登录" : "Sign in"}</button>
              <button type="button" aria-label={zh ? "删除" : "Remove"} className={button + " text-err"} onClick={() => sure ? void act("remove") : confirm(true)} onBlur={() => confirm(false)}>{sure ? (zh ? "确认删除" : "Remove?") : <Trash2 size={16} />}</button>
            </>}
            <button className={button + " ml-auto g-picked"} disabled={busy}>{edit.id ? (zh ? "保存" : "Save") : add}</button>
          </div>
        </>}
        {error && <span role="alert" className="text-xs text-err">{error}</span>}
      </form>}
    </PopSurface>
  </Popover.Root>;
}
