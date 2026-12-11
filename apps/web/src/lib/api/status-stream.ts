import { useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import * as instances from "./instances";
import type { ServiceInstance, ServiceInstanceStatus } from "./types";

// Opens an SSE subscription for an Environment's ServiceInstance statuses and
// patches the instances list cache live.
export function useEnvStatusStream(project: string, env: string) {
  const queryClient = useQueryClient();

  useEffect(() => {
    if (!project || !env) return;
    const url = `/api/sse/projects/${encodeURIComponent(project)}/environments/${encodeURIComponent(env)}/status`;
    const es = new EventSource(url);

    es.onmessage = (event) => {
      try {
        const statuses: Record<string, ServiceInstanceStatus> = JSON.parse(
          event.data,
        );
        const queryKey = instances.list(project, env).queryKey;
        const prev = queryClient.getQueryData<ServiceInstance[]>(queryKey);
        if (!prev) return;
        const known = new Set(prev.map((si) => si.name));
        if (Object.keys(statuses).some((name) => !known.has(name))) {
          queryClient.invalidateQueries({ queryKey });
        }
        queryClient.setQueryData<ServiceInstance[]>(queryKey, (current) =>
          current?.map((si) => {
            const nextStatus = statuses[si.name];
            if (!nextStatus) return si;
            return { ...si, status: nextStatus };
          }),
        );
        for (const [name, status] of Object.entries(statuses)) {
          queryClient.setQueryData<ServiceInstance>(
            instances.get(project, env, name).queryKey,
            (current) => (current ? { ...current, status } : current),
          );
        }
      } catch {
        // ignore malformed frames
      }
    };

    return () => es.close();
  }, [project, env, queryClient]);
}
