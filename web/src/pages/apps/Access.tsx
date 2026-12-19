import { Card } from "@glimstone/react/Card";
import type { AndroidStatus } from "../../lib/api";
import { useT } from "../../lib/i18n";

/** Access says in one sentence what the phone still has to allow. */
export function Access({ status }: { status: AndroidStatus }) {
  const { t } = useT();
  const missing = [!status.storageAccess && t("android.needStorage"), !status.root && t("android.needRoot")].filter(
    (line): line is string => line !== false,
  );
  if (missing.length === 0) return null;
  return (
    <Card hueIndex={0}>
      <ul className="flex flex-col gap-2 text-sm text-stone-text">
        {missing.map((line) => (
          <li key={line}>{line}</li>
        ))}
      </ul>
    </Card>
  );
}
