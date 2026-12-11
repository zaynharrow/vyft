import { mutationOptions, queryOptions } from "@tanstack/react-query";
import { queryClient } from "../reactquery";
import { requestJSON, requestVoid } from "./client";
import type { Registry } from "./types";

export interface UpsertRegistryArgs {
  name: string;
  server: string;
  username: string;
  password: string;
}

export const list = () =>
  queryOptions({
    queryKey: ["registries"] as const,
    queryFn: () => requestJSON<Registry[]>("/registries"),
  });

export const create = mutationOptions({
  mutationFn: (args: UpsertRegistryArgs) =>
    requestJSON<Registry>("/registries", {
      method: "POST",
      body: JSON.stringify(args),
    }),
  onSuccess: () => {
    queryClient.invalidateQueries({ queryKey: ["registries"] });
  },
});

export const remove = mutationOptions({
  mutationFn: (name: string) =>
    requestVoid(`/registries/${encodeURIComponent(name)}`, {
      method: "DELETE",
    }),
  onSuccess: () => {
    queryClient.invalidateQueries({ queryKey: ["registries"] });
  },
});
