import { useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import * as observability from "./observability";
import type { ServiceEvent } from "./types";

// Opens an SSE subscription for live Kubernetes events on a ServiceInstance
// and merges updates into the events query cache.
export function useServiceEventsStream(
  project: string,
  env: string,
  service: string,
) {
  const queryClient = useQueryClient();

  useEffect(() => {
    if (!project || !env || !service) return;
    const url = `/api/sse/projects/${encodeURIComponent(project)}/environments/${encodeURIComponent(env)}/services/${encodeURIComponent(service)}/events`;
    const es = new EventSource(url);

    es.onmessage = (msg) => {
      try {
        const incoming: ServiceEvent = JSON.parse(msg.data);
        const key = observability.events(project, env, service).queryKey;
        queryClient.setQueryData<ServiceEvent[]>(key, (prev) => {
          const list = prev ?? [];
          const idx = list.findIndex((e) => e.id === incoming.id);
          if (idx >= 0) {
            const next = [...list];
            next[idx] = incoming;
            return next;
          }
          return [...list, incoming];
        });
      } catch {
        // ignore malformed frames
      }
    };

    return () => es.close();
  }, [project, env, service, queryClient]);
}
