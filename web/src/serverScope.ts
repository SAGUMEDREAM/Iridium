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

function storage(kind: "localStorage" | "sessionStorage"): Storage {
  const keys = () => Object.keys(globalThis[kind]).filter((k) => k.startsWith(scoped("")));
  return {
    getItem: (k) => globalThis[kind].getItem(scoped(k)),
    setItem: (k, v) => globalThis[kind].setItem(scoped(k), v),
    removeItem: (k) => globalThis[kind].removeItem(scoped(k)),
    get length() { return serverID ? keys().length : globalThis[kind].length; },
    key: (i) => serverID ? keys()[i]?.slice(scoped("").length) ?? null : globalThis[kind].key(i),
    clear: () => keys().forEach((k) => globalThis[kind].removeItem(k)),
  };
}

export const localStorage = storage("localStorage");
export const sessionStorage = storage("sessionStorage");
