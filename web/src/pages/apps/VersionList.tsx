import { useCallback, useEffect, useState } from "react";
import { ConfirmButton } from "../../components/ConfirmButton";
import { Toggle } from "../../components/Toggle";
import { IconRestore } from "../../components/navGlyphs";
import { getAndroidVersions, patchAndroidVersion, restoreAndroidVersion, type AppVersion } from "../../lib/api";
import { PART_KEY } from "../../lib/androidApps";
import { humanBytes } from "../../lib/forecast";
import { useT } from "../../lib/i18n";
import { relativeTime } from "../../lib/reltime";
import { useToast } from "../../lib/toast";

interface Props {
  pkg: string;
  root: boolean;
  /** With Shizuku ready a phone without root can restore permissions. */
  shizuku?: boolean;
  running: boolean;
  onStarted: () => void;
}

/** VersionList lists every backup of an app with a note field, a protect
 *  switch and a way to put that version back. */
export function VersionList({ pkg, root, shizuku = false, running, onStarted }: Props) {
  const { t } = useT();
  const { push } = useToast();
  const [versions, setVersions] = useState<AppVersion[] | null>(null);

  const load = useCallback(() => {
    getAndroidVersions(pkg)
      .then((r) => setVersions(r.ok ? (r.versions ?? []) : []))
      .catch(() => setVersions([]));
  }, [pkg]);

  useEffect(load, [load, running]);

  async function change(v: AppVersion, patch: { note?: string; protected?: boolean }) {
    const r = await patchAndroidVersion(v.id, patch).catch(() => null);
    if (!r?.ok) push(r?.error ?? t("settings.error"), "fail");
    load();
  }

  async function restore(v: AppVersion) {
    const r = await restoreAndroidVersion(v.id).catch(() => null);
    if (!r?.ok) push(r?.error ?? t("settings.error"), "fail");
    onStarted();
  }

  if (versions === null) return null;
  if (versions.length === 0) return <p className="text-sm text-stone-textMuted">{t("android.versions.none")}</p>;

  return (
    <ul className="flex flex-col gap-3">
      {versions.map((v) => (
        <li key={v.id} className="flex flex-col gap-2 rounded-card bg-stone-surface2 p-3">
          <div className="text-sm text-stone-text">
            {t(PART_KEY[v.part])}
            <span className="text-stone-textMuted">{` · ${relativeTime(t, v.at)} · ${humanBytes(v.bytes)}`}</span>
          </div>
          <input
            defaultValue={v.note}
            onBlur={(e) => e.target.value.trim() !== v.note && void change(v, { note: e.target.value.trim() })}
            placeholder={t("android.versions.note")}
            aria-label={t("android.versions.note")}
            className="glim-input w-full"
          />
          <div className="flex flex-wrap items-center gap-3">
            <Toggle checked={v.protected} onChange={(next) => void change(v, { protected: next })} label={t("android.versions.protect")} />
            <ConfirmButton
              label={t("android.versions.restore")}
              labelKey="android.versions.restore"
              verb="overwrite"
              question={t("android.versions.restoreAsk")}
              glyph={<IconRestore />}
              disabled={running || (!root && v.part !== "apk" && !(shizuku && v.part === "perms"))}
              onConfirm={() => void restore(v)}
            />
          </div>
        </li>
      ))}
    </ul>
  );
}
