import { setStartWith, type Container } from "../../lib/api";
import type { useT } from "../../lib/i18n";
import { SettingRow } from "../storage/rows";
import { ContainerPicker } from "./ContainerPicker";

type T = ReturnType<typeof useT>["t"];

/** StartWithRow picks the containers a start test restores and starts beside
 *  this one, such as its database. Only a container with a backup can be
 *  restored, so only those are offered. */
export function StartWithRow({ name, initial, containers, t }: { name: string; initial: string[]; containers: Container[]; t: T }) {
  const candidates = containers.filter((c) => c.name !== name && !c.self && c.lastBackup != null);
  return (
    <SettingRow label={t("settings.startWith")} hint={t("settings.startWithHint")}>
      <ContainerPicker
        initial={initial}
        candidates={candidates}
        title={t("settings.startWith")}
        emptyText={t("settings.startWithNoCandidates")}
        missingText={t("settings.startWithNoBackup")}
        save={(names) => setStartWith(name, names)}
        t={t}
      />
    </SettingRow>
  );
}
