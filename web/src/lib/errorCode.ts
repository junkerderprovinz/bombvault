// The kinds of failure the server names with a code next to the raw error text.
// Keep in step with internal/errcode: a code listed there and missing here
// falls back to the raw text, a code listed here and gone there is dead.

import type { TranslationKey } from "./i18n";

/** A place in the app where the next step is done, as a route and the name of
 *  the page it opens. */
export interface ErrorPlace {
  path: string;
  label: TranslationKey;
}

const STORAGE: ErrorPlace = { path: "/storage", label: "storage.title" };
const VERIFY: ErrorPlace = { path: "/settings/integrity", label: "activityLog.typeVerify" };
const INTEGRATIONS: ErrorPlace = { path: "/settings/integrations", label: "settings.tab.integrations" };

/** Every code and the place its next step is done, if it has one. */
export const ERROR_CODES = {
  "repo-locked": VERIFY,
  "wrong-password": STORAGE,
  "repo-missing": STORAGE,
  "disk-full": undefined,
  "nearly-full": STORAGE,
  "permission-denied": undefined,
  "dns-failed": undefined,
  "network-failed": undefined,
  timeout: undefined,
  "bucket-missing": STORAGE,
  "storage-access": STORAGE,
  "ssh-auth": INTEGRATIONS,
  "ssh-host-key": INTEGRATIONS,
  "container-missing": undefined,
  "container-not-running": undefined,
  "docker-unreachable": undefined,
  "port-in-use": undefined,
  "vm-unreachable": INTEGRATIONS,
  "vm-missing": undefined,
  "db-dump-login": undefined,
  "db-dump-failed": undefined,
  "snapshot-damaged": VERIFY,
  "repo-damaged": VERIFY,
  "source-unreachable": undefined,
  "storage-gone": STORAGE,
  interrupted: undefined,
  "cloud-sign-in": STORAGE,
  certificate: STORAGE,
} as const satisfies Record<string, ErrorPlace | undefined>;

export type ErrorCode = keyof typeof ERROR_CODES;

/** Whether a code from the server is one this client explains. */
export function isErrorCode(code: string | null | undefined): code is ErrorCode {
  return !!code && Object.prototype.hasOwnProperty.call(ERROR_CODES, code);
}

/** The place a code's next step leads to, undefined when it has none. */
export function errorPlace(code: ErrorCode): ErrorPlace | undefined {
  return ERROR_CODES[code];
}
