import type { ReactNode } from "react";
import type { TranslationKey } from "./i18n";

/**
 * withLtrFragments wraps each literal fragment of a translated sentence in its
 * own dir="ltr" span, for paths baked into the translation rather than passed
 * in as a value. A fragment starting with a letter keeps its direction inside
 * RTL prose, but "/" is a neutral bidi character, so an unisolated leading
 * slash moves to the far end ("/mnt/x" shows as "mnt/x/" in Arabic and
 * Hebrew). Only the fragment is pinned; the sentence keeps the page's
 * direction.
 *
 * Paths are not translated, so the fragments match in every locale. They are
 * matched in list order and wrapped text is not matched again, so list a full
 * path before a shorter one it contains.
 */
export function withLtrFragments(text: string, fragments: readonly string[]): ReactNode {
  let parts: ReactNode[] = [text];
  fragments.forEach((frag, fi) => {
    if (!frag) return;
    parts = parts.flatMap((part, pi): ReactNode[] => {
      if (typeof part !== "string" || !part.includes(frag)) return [part];
      const pieces = part.split(frag);
      const out: ReactNode[] = [];
      pieces.forEach((piece, i) => {
        if (piece) out.push(piece);
        if (i < pieces.length - 1) {
          out.push(
            <span key={`${fi}-${pi}-${i}`} dir="ltr" className="font-mono text-start">
              {frag}
            </span>
          );
        }
      });
      return out;
    });
  });
  return parts;
}

/**
 * withLtrPlaceholder replaces `token` with `value` inside a dir="ltr" span, for
 * a path only known at render time, such as the folder a scan stopped in. A
 * plain `.replace("{path}", value)` would leave the value with the same
 * leading-slash bug. A missing token leaves the sentence unchanged.
 */
export function withLtrPlaceholder(text: string, token: string, value: string): ReactNode {
  const pieces = text.split(token);
  const out: ReactNode[] = [];
  pieces.forEach((piece, i) => {
    if (piece) out.push(piece);
    if (i < pieces.length - 1) {
      out.push(
        <span key={`v-${i}`} dir="ltr" className="font-mono text-start">
          {value}
        </span>
      );
    }
  });
  return out;
}

/**
 * withLtrIsolates is the plain-string form of withLtrFragments, for text that
 * cannot hold markup, such as an InfoBubble tip that is also the trigger's
 * aria-label. Each fragment is wrapped in U+2066 LEFT-TO-RIGHT ISOLATE and
 * U+2069 POP DIRECTIONAL ISOLATE, the characters HTML's dir attribute is
 * defined by. Both are zero-width and ignored by screen readers, so the
 * accessible name does not change. It shares the fragment lists, and their
 * guard in ltrFragments.test.ts, with withLtrFragments.
 */
export function withLtrIsolates(text: string, fragments: readonly string[]): string {
  // Same precedence as withLtrFragments: wrapped text is not matched again.
  let parts: { text: string; wrapped: boolean }[] = [{ text, wrapped: false }];
  for (const frag of fragments) {
    if (!frag) continue;
    parts = parts.flatMap((part) => {
      if (part.wrapped || !part.text.includes(frag)) return [part];
      const pieces = part.text.split(frag);
      const out: { text: string; wrapped: boolean }[] = [];
      pieces.forEach((piece, i) => {
        if (piece) out.push({ text: piece, wrapped: false });
        if (i < pieces.length - 1) out.push({ text: frag, wrapped: true });
      });
      return out;
    });
  }
  return parts.map((p) => (p.wrapped ? isolateLtr(p.text) : p.text)).join("");
}

/**
 * isolateLtr keeps a value put into a sentence, such as "4m 10s" or a date, in
 * one left-to-right piece. Digits and the spaces and commas between them are
 * weak or neutral in the bidi algorithm, so in Arabic or Hebrew prose "4m 10s"
 * shows as "10s 4m".
 */
export function isolateLtr(value: string): string {
  // Escapes, because a literal zero-width character is invisible in an editor
  // and easy to delete by accident.
  return `\u2066${value}\u2069`;
}

/**
 * isolateValue keeps a size in one piece too, but lets its unit choose the
 * direction, because Arabic writes the units in its own letters.
 */
export function isolateValue(value: string): string {
  return `\u2068${value}\u2069`;
}

/** offsite.repoLocalHint's standalone `/mnt` and its full example path. The
 *  relative "remotes/nas/bombvault" starts with a letter and needs no
 *  wrapping. */
export const REPO_LOCAL_HINT_LTR_FRAGMENTS = ["/mnt/remotes/nas/bombvault", "/mnt"] as const;

/** excludes.hint's leading-`/` example path. `.git` and `{a,b}` elsewhere in
 *  the same sentence start with a non-`/` character and already render
 *  correctly untouched. */
export const EXCLUDES_HINT_LTR_FRAGMENTS = ["/config/Library/.../Cache"] as const;

/** recovery.foreignAppdataDestHint's leading-`/` example pool path. */
export const FOREIGN_APPDATA_DEST_HINT_LTR_FRAGMENTS = ["/mnt/zfs"] as const;

/** BombVault's own config volume, named in prose by four different cards. */
export const CONFIG_VOLUME_LTR_FRAGMENTS = ["/config"] as const;

/** The Unraid USB mount, named by the flash drive's schedule and settings rows. */
export const BOOT_VOLUME_LTR_FRAGMENTS = ["/boot"] as const;

/** The path an instance serving a relay answers on, named in the relay card. */
export const RELAY_CONNECT_LTR_FRAGMENTS = ["/relay/connect"] as const;

/** The relay's paths and the UDP port a router forwards for direct links,
 *  named in the hint of the switch that serves the relay. */
export const RELAY_SERVE_LTR_FRAGMENTS = ["/relay/connect", "/relay/bridge", "/relay/ygg", "3443/udp"] as const;

/** notify.unraidPlatformMismatch names both the host path and the in-container
 *  one, so the longer `/host/boot` comes first. */
export const UNRAID_PLATFORM_MISMATCH_LTR_FRAGMENTS = ["/host/boot", "/boot"] as const;

/** excludes.placeholder's example path (the input's own placeholder text). */
export const EXCLUDES_PLACEHOLDER_LTR_FRAGMENTS = ["/config/Library/Application"] as const;

/** The Prometheus scrape endpoint, named by the metrics toggle and its hint. */
export const METRICS_ENDPOINT_LTR_FRAGMENTS = ["/metrics"] as const;

/** Apprise's endpoint. Only the `/notify/` prefix is pinned, since the `<key>`
 *  placeholder after it is translated in some locales (sl "ključ", sr "кључ")
 *  and the prefix holds the leading slash. */
export const APPRISE_ENDPOINT_LTR_FRAGMENTS = ["/notify/"] as const;

/** Apprise's endpoint without a key, which takes the addresses in the body. */
export const APPRISE_STATELESS_LTR_FRAGMENTS = ["/notify"] as const;

/** The authorized-keys path the VM SSH card tells the user to append to. */
export const VM_SSH_KEY_PATH_LTR_FRAGMENTS = ["/root/.ssh/authorized_keys"] as const;

/** The key file the replica dialog tells the user to append to on a ZFS server. */
export const REPLICA_KEY_PATH_LTR_FRAGMENTS = ["~/.ssh/authorized_keys"] as const;

/** The file BombVault pins host keys in, which the destination wizard names
 *  when a server's host key has changed. */
export const KNOWN_HOSTS_LTR_FRAGMENTS = ["/config/ssh/known_hosts"] as const;

/** The Unraid user share, which the ZFS texts name as the mapping that hides
 *  snapshots. */
export const USER_SHARE_LTR_FRAGMENTS = ["/mnt/user"] as const;

/** The mount root a dataset needs a mountpoint below. */
export const MOUNT_ROOT_LTR_FRAGMENTS = ["/mnt"] as const;

/** Both spellings, for the fix that contrasts them. The longer one comes
 *  first so the bare mount root is only wrapped where it stands alone. */
export const USER_SHARE_VS_MOUNT_ROOT_LTR_FRAGMENTS = ["/mnt/user", "/mnt"] as const;

/** zfs.excludesHint's example pattern, measured from the item's dataset. */
export const ZFS_EXCLUDE_EXAMPLE_LTR_FRAGMENTS = ["/plex/Library/Cache"] as const;

/** cadence.cronInvalid's worked example. Not a path, but the same bug: a run of
 *  digits, spaces, `*` and `/` is entirely weak/neutral bidi classes, so an RTL
 *  paragraph reorders the whole expression and the user is shown a cron line
 *  they cannot type back. */
export const CRON_EXAMPLE_LTR_FRAGMENTS = ["0 */6 * * *"] as const;

/** The three paths a cloud assistant calls, which a reverse proxy has to let
 *  through for sign-in through OAuth. */
export const MCP_OAUTH_PATHS_LTR_FRAGMENTS = ["/.well-known/", "/oauth/", "/mcp"] as const;

/** Where TrueNAS keeps the data of an app that uses ixVolume storage. */
export const IX_APPS_LTR_FRAGMENTS = ["/mnt/.ix-apps"] as const;

/** Where a restored plugin's file sits on the flash. The name is put in after
 *  the isolation, so it lands inside it. */
export const FLASH_PLUGIN_PATH_LTR_FRAGMENTS = ["/boot/config/plugins/{name}.plg"] as const;
/** Where the public API lives, and where its description is. */
export const API_BASE_LTR_FRAGMENTS = ["/api/v1"] as const;
export const API_DESCRIPTION_LTR_FRAGMENTS = ["/api/v1/openapi.json"] as const;
/** The two rest-server paths a direct repository may take, the longer first. */
export const REST_PATH_EXAMPLE_LTR_FRAGMENTS = ["/user/files-direct", "/files-direct"] as const;

/**
 * LTR_FRAGMENTS_BY_KEY maps each translation key to its fragment list. The
 * match is a literal substring, so a translator retyping a path silently
 * unprotects that locale. ltrFragments.test.ts checks this map against the
 * real locale tables, requires every `*_LTR_FRAGMENTS` export to appear here,
 * and derives from en which keys need an entry.
 */
export const LTR_FRAGMENTS_BY_KEY = {
  "offsite.repoLocalHint": REPO_LOCAL_HINT_LTR_FRAGMENTS,
  "relay.serveHint": RELAY_SERVE_LTR_FRAGMENTS,
  "relay.instanceCert": RELAY_CONNECT_LTR_FRAGMENTS,
  "excludes.hint": EXCLUDES_HINT_LTR_FRAGMENTS,
  "recovery.foreignAppdataDestHint": FOREIGN_APPDATA_DEST_HINT_LTR_FRAGMENTS,
  "config.enabledHint": CONFIG_VOLUME_LTR_FRAGMENTS,
  "settings.cacheHint": CONFIG_VOLUME_LTR_FRAGMENTS,
  "excludes.placeholder": EXCLUDES_PLACEHOLDER_LTR_FRAGMENTS,
  "jobs.flashScheduleHint": BOOT_VOLUME_LTR_FRAGMENTS,
  "settings.flashEnabledHint": BOOT_VOLUME_LTR_FRAGMENTS,
  "notify.unraidPlatformMismatch": UNRAID_PLATFORM_MISMATCH_LTR_FRAGMENTS,
  "notify.appriseHint": APPRISE_ENDPOINT_LTR_FRAGMENTS,
  "notify.appriseUrlsHint": APPRISE_STATELESS_LTR_FRAGMENTS,
  "settings.metricsEnable": METRICS_ENDPOINT_LTR_FRAGMENTS,
  "settings.metricsHint": METRICS_ENDPOINT_LTR_FRAGMENTS,
  "vm.ssh.publicKey": VM_SSH_KEY_PATH_LTR_FRAGMENTS,
  "zfs.replica.add.authorizeHint": REPLICA_KEY_PATH_LTR_FRAGMENTS,
  "dest.keyInstall.err.hostKey": KNOWN_HOSTS_LTR_FRAGMENTS,
  "cadence.cronInvalid": CRON_EXAMPLE_LTR_FRAGMENTS,
  "zfs.code.shfs-only": USER_SHARE_LTR_FRAGMENTS,
  "zfs.fix.shfs-only": USER_SHARE_VS_MOUNT_ROOT_LTR_FRAGMENTS,
  "zfs.fix.legacy-mount": MOUNT_ROOT_LTR_FRAGMENTS,
  "zfs.excludesHint": ZFS_EXCLUDE_EXAMPLE_LTR_FRAGMENTS,
  "mcp.oauthProxyNote": MCP_OAUTH_PATHS_LTR_FRAGMENTS,
  "flash.pluginRestored": FLASH_PLUGIN_PATH_LTR_FRAGMENTS,
  "snapshots.outsideHostHint": IX_APPS_LTR_FRAGMENTS,
  "api.hint": API_BASE_LTR_FRAGMENTS,
  "api.addressHint": API_DESCRIPTION_LTR_FRAGMENTS,
  "api.descriptionHint": API_DESCRIPTION_LTR_FRAGMENTS,
  "placementCode.restPathTooDeep": REST_PATH_EXAMPLE_LTR_FRAGMENTS,
} as const satisfies Record<string, readonly string[]>;

/**
 * tLtr translates `key` and isolates its registered fragments in one step, so
 * a call site cannot forget the isolation: `tip={tLtr(t, "settings.flashEnabledHint")}`.
 * A key without fragments passes through unchanged. It returns withLtrIsolates'
 * plain string, which tip, hint, label and placeholder props need.
 */
export function tLtr(t: (key: TranslationKey) => string, key: TranslationKey): string {
  const fragments = (LTR_FRAGMENTS_BY_KEY as Record<string, readonly string[]>)[key];
  const text = t(key);
  return fragments ? withLtrIsolates(text, fragments) : text;
}
