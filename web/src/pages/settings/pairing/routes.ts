import type { RelayRoute } from "@glimstone/core";
import type { GroupMember } from "../../../lib/api";

/** memberRoute is the way calls to a connected member take. */
export function memberRoute(m: Pick<GroupMember, "direct" | "linked">): RelayRoute {
  if (m.direct) return "lan";
  return m.linked ? "yggdrasil" : "relay";
}

/** memberRoutes names each way the members take once. */
export function memberRoutes(members: readonly GroupMember[]): RelayRoute[] {
  return [...new Set(members.map(memberRoute))];
}
