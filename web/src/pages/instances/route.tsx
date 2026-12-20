// The way calls to a member take, in the words and colours of the relay card.
import { relayViaBadges, type BadgeSize, type RelayRoute } from "@glimstone/core";
import { relayCardText } from "@glimstone/core/relayCardTexts";
import { Badge } from "@glimstone/react/Badge";
import { useT } from "../../lib/i18n";

/** A connected member, as far as the way to it goes. */
export type Reached = { direct: boolean; linked?: boolean };

function memberRoute(m: Reached): RelayRoute {
  if (m.direct) return "lan";
  return m.linked ? "yggdrasil" : "relay";
}

/** memberRoutes names each way the members take once. */
export function memberRoutes(members: readonly Reached[]): RelayRoute[] {
  return [...new Set(members.map(memberRoute))];
}

export function routeBadge(member: Reached, lang: string) {
  return relayViaBadges([memberRoute(member)], relayCardText(lang))[0];
}

export function RouteBadge({ member, size }: { member: Reached; size?: BadgeSize }) {
  const { tone, word } = routeBadge(member, useT().lang);
  return (
    <Badge tone={tone} size={size}>
      {word}
    </Badge>
  );
}
