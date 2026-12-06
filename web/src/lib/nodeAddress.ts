// The receiving server takes the same address check before it stores one.
// Doing it here as well lets the field say what is wrong while it is typed.

/** What is wrong with an address nodes are to reach the receiver at, or this
 *  instance a node at: not an address at all, or plain http to a server on
 *  the internet. */
export type NodeAddressProblem = "form" | "plain";

function ipv4(host: string): number[] | null {
  const parts = host.split(".");
  if (parts.length !== 4 || !parts.every((p) => /^\d{1,3}$/.test(p) && Number(p) < 256)) return null;
  return parts.map(Number);
}

// The private ranges, loopback, and the carrier-grade NAT range where
// Tailscale and other overlay networks give out addresses.
function privateV4([a, b]: number[]): boolean {
  return a === 10 || a === 127 || (a === 172 && b >= 16 && b < 32) || (a === 192 && b === 168) || (a === 100 && b >= 64 && b < 128);
}

function privateV6(host: string): boolean {
  const bare = host.replace(/^\[|\]$/g, "").toLowerCase();
  return bare === "::1" || /^f[cd][0-9a-f]{0,2}:/.test(bare);
}

/** A node's own rest-server serves its repositories at its root, so with
 *  `atRoot` an address that names a folder is no address for it. */
export function nodeAddressProblem(raw: string, atRoot = false): NodeAddressProblem | null {
  const text = raw.trim();
  if (text === "") return null;
  let url: URL;
  try {
    url = new URL(text);
  } catch {
    return "form";
  }
  if (!url.host || url.username || url.password || url.search || url.hash) return "form";
  if (atRoot && url.pathname !== "/") return "form";
  if (url.protocol === "https:") return null;
  if (url.protocol !== "http:") return "form";
  const v4 = ipv4(url.hostname);
  if (v4) return privateV4(v4) ? null : "plain";
  return url.hostname.startsWith("[") && privateV6(url.hostname) ? null : "plain";
}

// Names that only resolve on the network they belong to.
const LOCAL_SUFFIXES = [".local", ".lan", ".home", ".home.arpa", ".internal", ".localdomain", ".fritz.box"];

/** privateAddress reports an address only the home network reaches: a
 *  private IP, or a name with no public domain. A laptop that leaves the
 *  house cannot back up to it unless it joins that network, over a VPN for
 *  example. An overlay network's address counts as reachable, since the
 *  laptop takes that network along. */
export function privateAddress(raw: string): boolean {
  let url: URL;
  try {
    url = new URL(raw.trim());
  } catch {
    return false;
  }
  const host = url.hostname.toLowerCase();
  const v4 = ipv4(host);
  if (v4) return privateV4(v4) && !(v4[0] === 100 && v4[1] >= 64 && v4[1] < 128);
  if (host.startsWith("[")) return privateV6(host);
  if (host.endsWith(".ts.net")) return false;
  return !host.includes(".") || LOCAL_SUFFIXES.some((suffix) => host.endsWith(suffix));
}
