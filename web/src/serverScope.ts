// One immutable target for the lifetime of this document. No shared "current"
// cookie: old tabs and writes in flight always address their own server.
export interface WebServer {
 desktop?: boolean;
  id: string;
  label: string;
  name: string;
  origin: string;
  node: string;
}

export const serversPath = "/web-servers";
export const serverID = typeof document === "undefined" ? "" : document.querySelector<HTMLMetaElement>('meta[name="ir-server"]')?.content ?? "";
export const prefixFor = (id: string) => id ? serversPath + "/" + id : "";
export const serverPrefix = prefixFor(serverID);
export const scoped = (key: string) => serverID ? serverID + ":" + key : key;
export const resource = (url: string) => /^\/(v1|_ir)\//.test(url) ? serverPrefix + url : url;

export async function listServers(): Promise<WebServer[]> {
  const r = await fetch(serversPath, { cache: "no-store" });
  if (!r.ok) throw new Error("servers");
  return r.json();
}

// Mark scopes independently so simultaneous tabs cannot overwrite a registry.
if (serverID) {
  try { globalThis.localStorage.setItem("ir-scope:" + serverID, "1"); } catch {}
}
const remoteKey = (key: string) => {
  const scope = key.split(":", 1)[0]!;
  if (/^(?:[a-z2-7]{26}|desktop-[0-9a-f]{32})$/.test(scope)) return true;
  try { return globalThis.localStorage.getItem("ir-scope:" + scope) === "1"; } catch { return false; }
};

function storage(kind: "localStorage" | "sessionStorage"): Storage {
  const keys = () => Object.keys(globalThis[kind]).filter(k => serverID
    ? k.startsWith(scoped(""))
    : !k.startsWith("ir-scope:") && !remoteKey(k));
  return {
    getItem: (k) => globalThis[kind].getItem(scoped(k)),
    setItem: (k, v) => globalThis[kind].setItem(scoped(k), v),
    removeItem: (k) => globalThis[kind].removeItem(scoped(k)),
    get length() { return keys().length; },
    key: (i) => keys()[i]?.slice(scoped("").length) ?? null,
    clear: () => keys().forEach((k) => globalThis[kind].removeItem(k)),
  };
}

export const localStorage = storage("localStorage");
export const sessionStorage = storage("sessionStorage");
