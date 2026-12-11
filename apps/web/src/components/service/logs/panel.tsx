import { useQuery } from "@tanstack/react-query";
import { ArrowDown, Check, Copy } from "@phosphor-icons/react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { toast } from "sonner";
import { ScrollArea } from "@/components/ui/scroll-area";
import * as api from "@/lib/api";
import { useCan } from "@/lib/auth";
import { cn } from "@/lib/utils";

const POLL_INTERVAL_MS = 2_500;
const AT_BOTTOM_THRESHOLD_PX = 24;

const levelClass: Record<string, string> = {
  error: "text-rose-600 dark:text-rose-400",
  warn: "text-amber-600 dark:text-amber-400",
};

function formatTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleTimeString([], {
    hour12: false,
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

const HTTP_LINE_RE =
  /^(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\s+(\S+)\s+(\d{3})(.*)$/;

function statusTone(code: number): string {
  if (code >= 500) return "text-rose-600 dark:text-rose-400 font-medium";
  if (code >= 400) return "text-amber-600 dark:text-amber-400 font-medium";
  return "text-muted-foreground";
}

function LogMessage({ message, level }: { message: string; level?: string }) {
  if (level && levelClass[level]) {
    return <span className={cn("flex-1", levelClass[level])}>{message}</span>;
  }

  const httpMatch = HTTP_LINE_RE.exec(message);
  if (httpMatch && httpMatch[1] && httpMatch[2] && httpMatch[3]) {
    const method = httpMatch[1];
    const route = httpMatch[2];
    const statusStr = httpMatch[3];
    const rest = httpMatch[4] ?? "";
    const code = Number.parseInt(statusStr, 10);
    return (
      <span className="flex-1">
        <span className="text-muted-foreground">{method}</span>{" "}
        <span className="text-foreground/90">{route}</span>{" "}
        <span className={cn("tabular-nums", statusTone(code))}>{statusStr}</span>
        {rest && <span className="text-muted-foreground/70">{rest}</span>}
      </span>
    );
  }

  return <span className="flex-1 text-foreground/85">{message}</span>;
}

export function LogsPanel({
  project,
  env,
  service,
  live = true,
  flush = false,
}: {
  project: string;
  env: string;
  service: string;
  live?: boolean;
  compact?: boolean;
  flush?: boolean;
}) {
  const scrollRef = useRef<HTMLDivElement>(null);
  const copyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [isFollowing, setIsFollowing] = useState(true);
  const [copied, setCopied] = useState(false);

  const can = useCan(project, env);
  const tail = useQuery({
    ...api.observability.logs(project, env, service),
    enabled: !!project && !!env && !!service && can("logs.read"),
    refetchInterval: live ? POLL_INTERVAL_MS : false,
  });

  const lines = useMemo(() => tail.data ?? [], [tail.data]);

  useEffect(() => {
    return () => {
      if (copyTimerRef.current) clearTimeout(copyTimerRef.current);
    };
  }, []);

  useEffect(() => {
    if (!isFollowing) return;
    const el = scrollRef.current;
    if (!el) return;
    el.scrollTop = el.scrollHeight;
  }, [lines.length, isFollowing]);

  const handleScroll = useCallback((e: React.UIEvent<HTMLDivElement>) => {
    const el = e.currentTarget;
    const distanceFromBottom = el.scrollHeight - el.scrollTop - el.clientHeight;
    setIsFollowing(distanceFromBottom <= AT_BOTTOM_THRESHOLD_PX);
  }, []);

  const jumpToBottom = useCallback(() => {
    const el = scrollRef.current;
    if (!el) return;
    el.scrollTo({ top: el.scrollHeight, behavior: "smooth" });
    setIsFollowing(true);
  }, []);

  const handleCopy = useCallback(async () => {
    if (lines.length === 0) return;
    const text = lines
      .map((line) => {
        const ts = formatTime(line.timestamp);
        return ts ? `${ts} ${line.message}` : line.message;
      })
      .join("\n");
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      if (copyTimerRef.current) clearTimeout(copyTimerRef.current);
      copyTimerRef.current = setTimeout(() => setCopied(false), 1500);
    } catch {
      toast.error("Failed to copy logs");
    }
  }, [lines]);

  return (
    <div
      className={cn(
        "group relative flex h-full flex-col overflow-hidden bg-surface",
        !flush && "rounded-[8px] border border-border",
      )}
    >
      {lines.length > 0 && (
        <button
          type="button"
          onClick={handleCopy}
          aria-label="Copy logs"
          title={copied ? "Copied" : "Copy logs"}
          className="absolute top-2.5 right-3 z-10 inline-flex size-7 cursor-pointer items-center justify-center rounded-[6px] border border-border bg-card/90 text-muted-foreground opacity-0 shadow-xs backdrop-blur-xs transition-all group-hover:opacity-100 hover:text-foreground focus-visible:opacity-100"
        >
          {copied ? (
            <Check className="size-3.5 text-emerald-500 dark:text-emerald-400" weight="regular" />
          ) : (
            <Copy className="size-3.5" weight="regular" />
          )}
        </button>
      )}

      {!can("logs.read") ? (
        <div className="flex flex-1 items-center justify-center text-xs text-muted-foreground">
          You don't have permission to read logs here.
        </div>
      ) : tail.isLoading ? (
        <div className="flex flex-1 items-center justify-center text-xs text-muted-foreground">
          Loading logs...
        </div>
      ) : tail.isError ? (
        <div className="flex flex-1 items-center justify-center text-xs text-muted-foreground">
          {tail.error.message || "Failed to load logs."}
        </div>
      ) : lines.length === 0 ? (
        <div className="flex flex-1 items-center justify-center text-xs text-muted-foreground">
          No pod logs yet.
        </div>
      ) : (
        <ScrollArea
          ref={scrollRef}
          onScroll={handleScroll}
          className="min-h-0 flex-1"
        >
          <div
            className={cn(
              "py-3 font-mono text-[11.5px] leading-[1.72] space-y-0.5",
              flush ? "px-5" : "px-3.5",
            )}
          >
            {lines.map((line, i) => (
              <div
                key={`${line.timestamp}-${line.pod}-${i}`}
                className="flex gap-3 rounded px-1.5 -mx-1.5 py-[1px] break-all hover:bg-black/[0.03] dark:hover:bg-white/[0.04] transition-colors"
              >
                <span className="shrink-0 text-muted-foreground/45 tabular-nums select-none">
                  {formatTime(line.timestamp)}
                </span>
                <LogMessage message={line.message} level={line.level} />
              </div>
            ))}
          </div>
        </ScrollArea>
      )}

      {!isFollowing && lines.length > 0 && (
        <button
          type="button"
          onClick={jumpToBottom}
          className="absolute right-3 bottom-3 inline-flex cursor-pointer items-center gap-1 rounded-full border bg-background/95 px-2.5 py-1 text-[11px] font-medium text-foreground shadow-sm backdrop-blur-xs hover:bg-accent transition-all animate-in fade-in-0 slide-in-from-bottom-1 duration-150"
        >
          <ArrowDown className="size-3" weight="regular" />
          Jump to bottom
        </button>
      )}
    </div>
  );
}
