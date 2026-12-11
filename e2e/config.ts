import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), "..");

export const KUBECONFIG =
  process.env.KUBECONFIG ?? resolve(repoRoot, ".kube", "config");

// Set VYFT_URL to test an install that is already reachable; otherwise the
// suite port-forwards to svc/vyft-ui in the cluster KUBECONFIG points at.
export const VYFT_URL = process.env.VYFT_URL;
export const FORWARD_PORT = Number(process.env.VYFT_FORWARD_PORT ?? 18080);
export const BASE_URL = VYFT_URL ?? `http://localhost:${FORWARD_PORT}`;

// The namespace Vyft is installed in.
export const VYFT_NAMESPACE = process.env.VYFT_NAMESPACE ?? "vyft";

// The test OIDC provider from hack/dex, reached through a port-forward and a
// browser host mapping (see playwright.config.ts).
export const DEX_HOST = "dex.dex.svc.cluster.local";
export const DEX_PORT = 5556;

// Saved logins, written by the setup project.
export const AUTH_DIR = resolve(dirname(fileURLToPath(import.meta.url)), ".auth");

export type User = "admin" | "alice" | "bob" | "carol" | "kilgore";

export const USERS: Record<Exclude<User, "admin">, { email: string; subject: string; connector: "email" | "mock" }> = {
  alice: { email: "alice@example.com", subject: "oidc:alice@example.com", connector: "email" },
  bob: { email: "bob@example.com", subject: "oidc:bob@example.com", connector: "email" },
  carol: { email: "carol@example.com", subject: "oidc:carol@example.com", connector: "email" },
  // Dex's mock connector user, in group "authors".
  kilgore: { email: "kilgore@kilgore.trout", subject: "oidc:kilgore@kilgore.trout", connector: "mock" },
};

export const DEX_PASSWORD = "password";

export function storageState(user: User): string {
  return resolve(AUTH_DIR, `${user}.json`);
}

export const SITE_URL = process.env.SITE_URL ?? "https://vyft.dev";
