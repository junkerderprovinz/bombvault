import { Selector } from "../../components/Selector";
import type { AppPart } from "../../lib/api";
import { APP_PARTS, PART_KEY, toggled } from "../../lib/androidApps";
import { useT } from "../../lib/i18n";

/** PartPicker chooses which parts of an app a backup or restore covers. */
export function PartPicker({
  value,
  onChange,
  disabled,
  root = true,
  shizuku = false,
}: {
  value: AppPart[];
  onChange: (next: AppPart[]) => void;
  disabled?: boolean;
  /** False on a phone without root, where only the app part can be chosen. */
  root?: boolean;
  /** With Shizuku ready a phone without root can also restore permissions. */
  shizuku?: boolean;
}) {
  const { t } = useT();
  return (
    <Selector
      items={APP_PARTS.map((p) => {
        const refused = !root && p !== "apk" && !(shizuku && p === "perms");
        return { id: p, label: t(PART_KEY[p]), disabled: refused, title: refused ? t("android.part.needsRoot") : undefined };
      })}
      label={t("android.parts")}
      select="many"
      active={new Set<string>(value)}
      onChange={(id) => onChange(toggled(value, id as AppPart))}
      disabled={disabled}
      inline
    />
  );
}
