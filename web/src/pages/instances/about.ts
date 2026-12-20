import { useEffect, useState } from "react";
import { memberAbout, selfAbout } from "../../lib/api";
import type { TranslationKey } from "../../lib/i18n";

/** How an instance says it runs, by the words the cards use for each. */
export const ABOUT_KINDS: Record<string, TranslationKey> = {
  container: "entry.settings.container",
  desktop: "mcp.kindDesktop",
  server: "nodes.kindServer",
};

export interface About {
  kind: string;
  system: string;
  version: string;
}

/** useAbout asks a connected member what it runs on, once. A member on an
 *  older release answers nothing, and its card keeps what it showed. */
export function useAbout(memberId: string, ask: boolean): About | null {
  const [about, setAbout] = useState<About | null>(null);
  useEffect(() => {
    if (!ask) return;
    let live = true;
    memberAbout(memberId)
      .then((res) => live && res.ok && setAbout({ kind: res.kind ?? "", system: res.system ?? "", version: res.version ?? "" }))
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [memberId, ask]);
  return ask ? about : null;
}

/** useSelfAbout reads what this instance itself runs on, null until it is known. */
export function useSelfAbout(): About | null {
  const [about, setAbout] = useState<About | null>(null);
  useEffect(() => {
    let live = true;
    selfAbout()
      .then((res) => live && setAbout(res))
      .catch(() => {});
    return () => {
      live = false;
    };
  }, []);
  return about;
}
