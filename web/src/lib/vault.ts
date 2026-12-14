import { withinBase } from "./base";

/** How the protected folder of the desktop app stands: set up, missing, or
 *  held by another program, or not on offer on this system. */
export type VaultState = "ready" | "missing" | "occupied" | "unsupported";

export interface VaultInfo {
  ok: boolean;
  state: VaultState;
  /** The rest-server address of the folder's service. */
  address?: string;
  /** Why a stopped service stopped, when it said so. */
  reason?: string;
}

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(withinBase(path), { ...init, headers: { "Content-Type": "application/json" } });
  const body = (await res.json().catch(() => null)) as T | null;
  if (body === null) throw new Error(`${res.status} ${res.statusText}`);
  return body;
}

/** GET /api/desktop/vault */
export const getVault = () => call<VaultInfo>("/api/desktop/vault");

/** POST /api/desktop/vault/install sets the service up after the system's
 *  administrator prompt. reason is "refused", "occupied", "failed" or "unsupported". */
export const installVault = () =>
  call<{ ok: boolean; state?: VaultState; reason?: "refused" | "occupied" | "failed" | "unsupported"; error?: string }>("/api/desktop/vault/install", {
    method: "POST",
    body: "{}",
  });

/** POST /api/desktop/vault/test tries to delete a file of the folder as the
 *  person signed in. Without a verdict, error says why. */
export const testVault = () =>
  call<{ ok: boolean; protected?: boolean; detail?: string; error?: string }>("/api/desktop/vault/test", { method: "POST", body: "{}" });

/** POST /api/desktop/vault/free prunes the folder under the retention rules
 *  after an administrator prompt, and says how many bytes that gave back. */
export const freeVault = () =>
  call<{ ok: boolean; freed?: number; reason?: "refused" | "failed"; error?: string }>("/api/desktop/vault/free", { method: "POST", body: "{}" });
