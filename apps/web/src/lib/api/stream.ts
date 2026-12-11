import type { QueryClient } from "@tanstack/react-query";

/**
 * Subscribes to a server-sent event stream. When the server closes it, for
 * example because the session expired, it re-checks the session (the auth
 * guard then sends the user to the login page) and reconnects with backoff.
 * Returns a function that unsubscribes.
 */
export function subscribe(
  url: string,
  queryClient: QueryClient,
  onMessage: (data: string) => void,
): () => void {
  let source: EventSource | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let delay = 1_000;
  let stopped = false;

  const connect = () => {
    source = new EventSource(url);
    source.onopen = () => {
      delay = 1_000;
    };
    source.onmessage = (event) => onMessage(event.data);
    source.onerror = () => {
      // While CONNECTING the browser retries by itself.
      if (stopped || source?.readyState !== EventSource.CLOSED) return;
      queryClient.invalidateQueries({ queryKey: ["auth", "me"] });
      timer = setTimeout(connect, delay);
      delay = Math.min(delay * 2, 30_000);
    };
  };
  connect();

  return () => {
    stopped = true;
    clearTimeout(timer);
    source?.close();
  };
}
