import type { SideRow } from "./api/types.gen";

// Older servers also include notes addressed to other people.
export const isMyNeed = (r: SideRow) => !!(r.asked || r.mine || r.at === "me");
