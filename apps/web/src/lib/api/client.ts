import { ApiError } from "./errors";
import type { ErrorCode } from "./types";

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

function toErrorCode(value: unknown): ErrorCode {
  switch (value) {
    case "BAD_REQUEST":
    case "UNAUTHORIZED":
    case "FORBIDDEN":
    case "NOT_FOUND":
    case "CONFLICT":
    case "INTERNAL":
      return value;
    default:
      return "INTERNAL";
  }
}

async function sendRequest(path: string, init?: RequestInit): Promise<Response> {
  const headers = new Headers(init?.headers);
  if (init?.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  const res = await fetch(`/api${path}`, { ...init, headers });
  if (!res.ok) {
    let code: ErrorCode = "INTERNAL";
    let message = res.statusText || `HTTP ${res.status}`;
    try {
      const body: unknown = await res.json();
      if (isRecord(body)) {
        code = toErrorCode(body.code);
        if (typeof body.message === "string" && body.message) {
          message = body.message;
        }
      }
    } catch {
      // non-JSON error body
    }
    throw new ApiError(code, message);
  }
  return res;
}

export async function requestJSON<T>(
  path: string,
  init?: RequestInit,
): Promise<T> {
  const res = await sendRequest(path, init);
  return res.json();
}

export async function requestVoid(
  path: string,
  init?: RequestInit,
): Promise<void> {
  await sendRequest(path, init);
}
