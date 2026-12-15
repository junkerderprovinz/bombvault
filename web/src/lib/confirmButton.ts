import type { ConfirmVerb } from "@glimstone/core";

/** How a confirm button asks: the verb of its question, or a question of the caller's own. */
export interface ConfirmAsk {
  verb?: ConfirmVerb;
  question?: string;
}
