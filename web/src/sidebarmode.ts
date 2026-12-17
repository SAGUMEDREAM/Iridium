// Sidebar display mode kept on this device alone (kumo, 2026-12-17): grouped (default) or recent
// (group-free vertical list ordered by latest activity, rendered on demand). No backend state.
import { deviceSetting } from "./devicesetting";

export type SidebarMode = "groups" | "recent";
export const SIDEBAR_MODE_KEY = "ir.sidebarMode";

export const sidebarMode = deviceSetting<SidebarMode>(
  SIDEBAR_MODE_KEY,
  (v) => (v === "recent" ? "recent" : "groups"),
  "groups",
);
