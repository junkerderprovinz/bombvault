import { useEffect, useState } from "react";
import { useT } from "../../lib/i18n";
import { countBackups, takeoverWarning, useTakeOver, type TakeoverEntry } from "../../lib/useTakeOver";
import { InstanceWindow } from "../../pages/instances/InstanceWindow";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { IconApply } from "../glyphs";
import { Rows, SettingRow } from "../storage/rows";

/**
 * LinkWindow lists the entries that are not installed, for the one the
 * entry ran as before it was renamed. Taking one over moves its backups and
 * settings here. The backups are counted up front, so the button that asks
 * can say how many go.
 */
export function LinkWindow({
  candidates,
  entry,
  onDone,
  onClose,
}: {
  /** The not-installed entries of the same kind, by the names their routes take. */
  candidates: string[];
  entry: TakeoverEntry;
  onDone: () => void;
  onClose: () => void;
}) {
  const { t } = useT();
  const { takeOver, busy } = useTakeOver(entry, onDone, t);
  const [counts, setCounts] = useState<Record<string, number | null>>({});
  const names = candidates.join("\n");

  useEffect(() => {
    let alive = true;
    for (const from of names.split("\n")) {
      void countBackups(entry.api, from).then((n) => alive && setCounts((c) => ({ ...c, [from]: n })));
    }
    return () => {
      alive = false;
    };
  }, [names, entry.api]);

  return (
    <InstanceWindow
      title={t("entry.menu.link")}
      hint={t("takeover.linkHint")}
      facts={t("entry.link.for").replace("{name}", () => entry.displayName)}
      onClose={onClose}
      footer={<Button label={t("common.cancel")} labelKey="common.cancel" tone="subtle" onClick={onClose} />}
    >
      <Rows as="ul">
        {candidates.map((from) => (
          <SettingRow key={from} as="li" label={from}>
            <ConfirmButton
              label={t("takeover.accept")}
              labelKey="takeover.accept"
              glyph={<IconApply />}
              tone="neutral"
              question={t("takeover.acceptAsk").replace("{old}", from)}
              warning={takeoverWarning(t, entry, from, counts[from] ?? null)}
              disabled={busy}
              onConfirm={() => void takeOver(from, () => undefined)}
            />
          </SettingRow>
        ))}
      </Rows>
    </InstanceWindow>
  );
}
