import { queryOptions } from "@tanstack/react-query";
import { requestJSON } from "./client";
import type { LogLine, ServiceEvent } from "./types";

export const logs = (project: string, env: string, service: string, limit = 200) =>
  queryOptions({
    queryKey: ["projects", project, "environments", env, "services", service, "logs"] as const,
    queryFn: async () => {
      const res = await requestJSON<{ lines: LogLine[] }>(
        `/projects/${encodeURIComponent(project)}/environments/${encodeURIComponent(env)}/services/${encodeURIComponent(service)}/logs?limit=${limit}`,
      );
      return res.lines ?? [];
    },
  });

export const events = (project: string, env: string, service: string) =>
  queryOptions({
    queryKey: ["projects", project, "environments", env, "services", service, "events"] as const,
    queryFn: () =>
      requestJSON<ServiceEvent[]>(
        `/projects/${encodeURIComponent(project)}/environments/${encodeURIComponent(env)}/services/${encodeURIComponent(service)}/events`,
      ),
  });
