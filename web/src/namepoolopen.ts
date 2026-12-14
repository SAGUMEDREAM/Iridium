import { api, queryClient } from "./api/client";

export const namePoolQ = (node?: string) => ({
  queryKey: ["namepool", node || ""] as const,
  queryFn: () => api.namePool(node),
  staleTime: 15_000,
});

export const namePoolAhead = (node?: string) => void queryClient.prefetchQuery(namePoolQ(node));
