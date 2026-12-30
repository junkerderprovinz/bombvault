import { componentText } from "@glimstone/core";
import { SavedSpace } from "@glimstone/react/SavedSpace";

import type { SharedSpace as Space } from "../../lib/api";
import { useT } from "../../lib/i18n";

/** SharedSpace draws what a shared repository saves, once it was measured. */
export function SharedSpace({ space }: { space?: Space }) {
  const { t, lang } = useT();
  if (!space) return <p className="text-xs text-stone-textMuted">{t("sharedUpkeep.notMeasured")}</p>;
  return (
    <SavedSpace
      parts={space.hosts.map((h) => ({ name: h.name || h.host, bytes: h.bytes }))}
      together={space.total}
      text={componentText(lang).savedSpace}
    />
  );
}
