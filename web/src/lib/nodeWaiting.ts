import type { NodeWaiting } from "./api";
import type { TranslationKey } from "./i18n";

/** What holds back a computer's backup, in a word and in a sentence that
 *  names the computer. */
export const WAITING: Record<NodeWaiting, { label: TranslationKey; tip: TranslationKey }> = {
  battery: { label: "nodes.wait.battery", tip: "nodes.waitTip.battery" },
  metered: { label: "nodes.wait.metered", tip: "nodes.waitTip.metered" },
  paused: { label: "nodes.wait.paused", tip: "nodes.waitTip.paused" },
  unreachable: { label: "nodes.wait.unreachable", tip: "nodes.waitTip.unreachable" },
};
