import { api } from "./api/client";

export const namePoolQ = (node?: string) => ({
  queryKey: ["namepool", node || ""] as const,
  queryFn: () => api.namePool(node),
  staleTime: 15_000,
});
