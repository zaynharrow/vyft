import { mutationOptions, queryOptions } from "@tanstack/react-query";
import { queryClient } from "../reactquery";
import { requestJSON, requestVoid } from "./client";
import type { AuthProviders, Me } from "./types";

export interface LoginArgs {
  username: string;
  password: string;
}

export const providers = () =>
  queryOptions({
    queryKey: ["auth", "providers"] as const,
    queryFn: () => requestJSON<AuthProviders>("/auth/providers"),
    staleTime: Infinity,
  });

export const me = () =>
  queryOptions({
    queryKey: ["auth", "me"] as const,
    queryFn: () => requestJSON<Me>("/auth/me"),
    staleTime: 30_000,
    retry: false,
  });

export const login = mutationOptions({
  mutationFn: (args: LoginArgs) =>
    requestJSON<Me>("/auth/login", {
      method: "POST",
      body: JSON.stringify(args),
    }),
  onSuccess: () => {
    queryClient.invalidateQueries({ queryKey: ["auth", "me"] });
  },
  // The login form shows the error itself.
  onError: () => {},
});

export const logout = mutationOptions({
  mutationFn: () => requestVoid("/auth/logout", { method: "POST" }),
  onSettled: () => {
    queryClient.clear();
  },
});

/** Where the SSO button sends the browser, returning to redirect after. */
export function oidcLoginURL(loginUrl: string, redirect: string): string {
  return `${loginUrl}?redirect=${encodeURIComponent(redirect)}`;
}
