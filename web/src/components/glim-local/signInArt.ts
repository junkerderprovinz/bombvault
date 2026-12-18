// Mirrors GlimStone's signInCardArt until the package carries it.
import type { SignInTileCard, SignInTileState } from "@glimstone/core";
import type { EmptyArtName } from "./emptyArt";

const ART: Record<SignInTileCard, string> = {
  password: "password",
  askPassword: "password",
  twoFactor: "two-factor",
  passkeys: "passkeys",
  sessions: "sessions",
  tokens: "tokens",
  services: "services",
  accounts: "accounts",
};

function noticeOf(s: SignInTileState, card: Exclude<SignInTileCard, "password">): "needsPassword" | "notLocal" | null {
  if (s.me?.via === "open") return card === "tokens" || card === "services" ? null : "needsPassword";
  if (!s.me?.password && (card === "twoFactor" || card === "passkeys")) return "notLocal";
  return null;
}

/**
 * The house picture a card's empty list or notice shows: the card's own thing
 * with a plus, a padlock while the app waits for a password, and sparks where
 * the sign-in service looks after it.
 */
export function signInCardArt(card: SignInTileCard, s: SignInTileState): EmptyArtName {
  const why = card === "password" ? null : noticeOf(s, card);
  return `signin-${ART[card]}${why ? (why === "needsPassword" ? "-waiting" : "-elsewhere") : ""}` as EmptyArtName;
}
