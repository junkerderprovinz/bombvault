import { useEffect, useMemo, useState } from "react";
import { Card } from "@glimstone/react/Card";
import { Button } from "../../components/Button";
import { Checkbox } from "../../components/Checkbox";
import { ChipFilter } from "../../components/ChipFilter";
import { ConfirmButton } from "../../components/ConfirmButton";
import { PageAction, PageActions } from "../../components/PageActions";
import { IconBackupNow, IconPencil, IconRestore } from "../../components/navGlyphs";
import { getAndroidApps, runAndroidApps, setAndroidLabels, type AndroidApp, type AppPart } from "../../lib/api";
import { APP_FILTERS, DEFAULT_PARTS, FILTER_KEY, filterApps, orderedParts, toggled, usableParts, type AppFilter } from "../../lib/androidApps";
import { humanBytes } from "../../lib/forecast";
import { useT } from "../../lib/i18n";
import { relativeTime } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { LabelEditor } from "./LabelEditor";
import { PartPicker } from "./PartPicker";
import { VersionList } from "./VersionList";

interface Props {
  /** Whether app backups can run at all. */
  root: boolean;
  running: boolean;
  onStarted: () => void;
}

export function AppList({ root, running, onStarted }: Props) {
  const { t } = useT();
  const { push } = useToast();
  const [apps, setApps] = useState<AndroidApp[] | null>(null);
  const [open, setOpen] = useState<string | null>(null);
  const [filter, setFilter] = useState<AppFilter>("user");
  const [query, setQuery] = useState("");
  const [picked, setPicked] = useState<string[]>([]);
  const [parts, setParts] = useState<AppPart[]>(DEFAULT_PARTS);

  useEffect(() => {
    let alive = true;
    getAndroidApps()
      .then((r) => alive && setApps(r.ok ? (r.apps ?? []) : []))
      .catch(() => alive && setApps([]));
    return () => {
      alive = false;
    };
  }, [running]);

  const shown = useMemo(() => filterApps(apps ?? [], filter, query), [apps, filter, query]);
  const allShown = shown.length > 0 && shown.every((a) => picked.includes(a.package));

  function selectShown() {
    const names = shown.map((a) => a.package);
    setPicked(allShown ? picked.filter((p) => !names.includes(p)) : [...new Set([...picked, ...names])]);
  }

  async function relabel(app: AndroidApp, labels: string[]) {
    setApps((list) => (list ?? []).map((a) => (a.package === app.package ? { ...a, labels } : a)));
    const r = await setAndroidLabels(app.package, labels).catch(() => null);
    if (!r?.ok) push(r?.error ?? t("settings.error"), "fail");
  }

  async function start(kind: "backup" | "restore") {
    const r = await runAndroidApps(kind, picked, orderedParts(chosen)).catch(() => null);
    if (!r?.ok) push(r?.error ?? t("settings.error"), "fail");
    onStarted();
  }

  const chosen = usableParts(parts, root);
  const canRun = !running && picked.length > 0 && chosen.length > 0;
  const count = t("android.apps.selected").replace("{n}", String(picked.length));

  return (
    <>
      <Card hueIndex={2}>
        <div className="flex flex-col gap-3">
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={t("android.apps.search")}
            aria-label={t("android.apps.search")}
            className="glim-input w-full"
          />
          <ChipFilter
            label={t("android.apps.show")}
            options={APP_FILTERS.map((key) => ({ key, label: t(FILTER_KEY[key]) }))}
            value={filter}
            onChange={setFilter}
          />
          <Checkbox checked={allShown} onChange={selectShown} label={t("android.apps.selectAll")} disabled={shown.length === 0} />
        </div>
        {apps !== null && shown.length === 0 ? (
          <p className="mt-4 text-sm text-stone-textMuted">{apps.length === 0 ? t("android.apps.noList") : t("android.apps.empty")}</p>
        ) : (
          <ul className="mt-4 flex flex-col">
            {shown.map((app) => (
              <li key={app.package} className="flex flex-wrap items-center gap-3 border-t border-stone-border py-2 first:border-t-0">
                {app.icon ? <img src={app.icon} alt="" width={36} height={36} className="rounded-lg" /> : <span className="size-9 rounded-lg bg-stone-surface" aria-hidden />}
                <div className="min-w-0 flex-1">
                  <Checkbox checked={picked.includes(app.package)} onChange={() => setPicked(toggled(picked, app.package))} label={app.label} />
                  <div className="truncate text-xs text-stone-textMuted">
                    {t("android.apps.version").replace("{version}", app.versionName || "?")}
                    {" · "}
                    {app.lastBackup > 0
                      ? `${t("android.apps.lastBackup").replace("{when}", relativeTime(t, app.lastBackup))}, ${humanBytes(app.bytes)}`
                      : t("android.apps.never")}
                  </div>
                </div>
                <Button
                  label={open === app.package ? t("android.versions.hide") : t("android.versions.show")}
                  labelKey={open === app.package ? "android.versions.hide" : "android.versions.show"}
                  tone="neutral"
                  glyph={<IconPencil />}
                  onClick={() => setOpen(open === app.package ? null : app.package)}
                />
                {open === app.package && (
                  <div className="flex w-full flex-col gap-3 ps-12">
                    <span className="text-xs text-stone-textMuted">{t("android.labels.title")}</span>
                    <LabelEditor value={app.labels ?? []} onChange={(labels) => void relabel(app, labels)} />
                    <VersionList pkg={app.package} root={root} running={running} onStarted={onStarted} />
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </Card>
      <PageActions>
        <PartPicker value={chosen} onChange={setParts} disabled={running} root={root} />
        <span className="text-sm text-stone-textMuted">{count}</span>
        <PageAction label={t("android.apps.backUp")} glyph={<IconBackupNow />} primary disabled={!canRun} onClick={() => void start("backup")} />
        <ConfirmButton
          label={t("android.apps.restore")}
          labelKey="android.apps.restore"
          verb="overwrite"
          question={t("android.apps.restoreAsk")}
          glyph={<IconRestore />}
          disabled={!canRun}
          onConfirm={() => void start("restore")}
        />
      </PageActions>
    </>
  );
}
