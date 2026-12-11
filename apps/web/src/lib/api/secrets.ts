import { mutationOptions, queryOptions } from "@tanstack/react-query";
import { queryClient } from "../reactquery";
import { requestJSON, requestVoid } from "./client";
import type { EnvSecret } from "./types";

export interface UpsertEnvSecretArgs {
  project: string;
  env: string;
  name: string;
  data: Record<string, string>;
}

export interface DeleteEnvSecretArgs {
  project: string;
  env: string;
  name: string;
}

export const list = (project: string, env: string) =>
  queryOptions({
    queryKey: ["projects", project, "environments", env, "secrets"] as const,
    queryFn: () =>
      requestJSON<EnvSecret[]>(
        `/projects/${encodeURIComponent(project)}/environments/${encodeURIComponent(env)}/secrets`,
      ),
  });

export const upsert = mutationOptions({
  mutationFn: ({ project, env, name, data }: UpsertEnvSecretArgs) =>
    requestJSON<EnvSecret>(
      `/projects/${encodeURIComponent(project)}/environments/${encodeURIComponent(env)}/secrets/${encodeURIComponent(name)}`,
      {
        method: "PUT",
        body: JSON.stringify({ data }),
      },
    ),
  onSuccess: (_data, vars) => {
    queryClient.invalidateQueries({
      queryKey: ["projects", vars.project, "environments", vars.env, "secrets"],
    });
  },
});

export const remove = mutationOptions({
  mutationFn: ({ project, env, name }: DeleteEnvSecretArgs) =>
    requestVoid(
      `/projects/${encodeURIComponent(project)}/environments/${encodeURIComponent(env)}/secrets/${encodeURIComponent(name)}`,
      { method: "DELETE" },
    ),
  onSuccess: (_data, vars) => {
    queryClient.invalidateQueries({
      queryKey: ["projects", vars.project, "environments", vars.env, "secrets"],
    });
  },
});
