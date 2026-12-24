// One image set: which disks it images, when and where to, how long it keeps
// its images, and the checks that show an image would start again. Under
// "new" the same form sets up a set, and the tabs come once it exists.
import { useEffect, useRef, useState, type CSSProperties } from "react";
import { useLocation, useNavigate, useParams } from "react-router-dom";
import { EmptyState } from "@glimstone/react/EmptyState";

import { BackButton } from "../components/BackButton";
import { Badge } from "../components/Badge";
import { Button } from "../components/Button";
import { type CadenceMode } from "../components/CadenceBuilder";
import { setDisks, useDiskData } from "../components/disks/diskData";
import { ImagerCard } from "../components/disks/ImagerCard";
import { DiskRow, FIELD } from "../components/disks/DiskRow";
import { DrillCards } from "../components/disks/DrillCards";
import { Note } from "../components/entry/Note";
import { IconDesktop, IconEye, IconSave } from "../components/glyphs";
import { IconBackupNow, IconDatabase, IconFiles, IconGear, IconRestore, IconTabIntegrity } from "../components/navGlyphs";
import { Notice } from "../components/Notice";
import { PageAction, PageActions } from "../components/PageActions";
import { PageTitle } from "../components/PageTitle";
import { PlanButton } from "../components/PlanButton";
import { Selector } from "../components/Selector";
import { KeepCountFields } from "../components/storage/keepFields";
import { LocationButtons } from "../components/storage/LocationButtons";
import { Rows, SettingRow } from "../components/storage/rows";
import type { StorageLocation } from "../lib/api";
import { hueVars } from "../lib/appearance";
import { IMAGE_KEEP_PRESETS, backUpDiskSet, hasBitLocker, type Disk, hasLinux, hasLvm, listDiskImages, saveDiskSet, type DiskImage, type DiskSet } from "../lib/disks";
import { humanBytes } from "../lib/forecast";
import { useT, type TranslationKey } from "../lib/i18n";
import { presetOf, type KeepCounts, type KeepPreset } from "../lib/keepPlan";
import { useProgress } from "../lib/progress";
import { PAGE_SHELL_RESPONSIVE } from "../lib/pageShell";
import { formatRecent } from "../lib/reltime";
import { useToast } from "../lib/toast";
import { Card, hueCounter, ToggleRow } from "./settings/shared";
import { EmptyArt } from "../components/emptyArt";

type Tab = "images" | "settings" | "verify";

const TABS: {
  id: Tab;
  label: TranslationKey;
  glyph: () => React.JSX.Element;
}[] = [
  { id: "images", label: "disks.tab.images", glyph: IconDatabase },
  { id: "settings", label: "nav.settings", glyph: IconGear },
  { id: "verify", label: "entry.tab.verify", glyph: IconTabIntegrity },
];

const PLAN_MODES: CadenceMode[] = ["off", "daily", "weekly", "cron"];

type KeepMode = KeepPreset | "custom";

const KEEP_MODES: { id: KeepMode; label: TranslationKey }[] = [
  { id: "short", label: "storage.keep.short" },
  { id: "balanced", label: "storage.keep.balanced" },
  { id: "long", label: "storage.keep.long" },
  { id: "custom", label: "storage.keep.custom" },
];

const LINUX_MODES: { id: DiskSet["linuxMode"]; label: TranslationKey; glyph: () => React.JSX.Element }[] = [
  { id: "files", label: "disks.linux.files", glyph: IconFiles },
  { id: "block", label: "disks.linux.block", glyph: IconDatabase },
];

const NEW_SET: DiskSet = {
  id: "",
  name: "",
  disks: [],
  linuxMode: "files",
  schedule: "weekly Sun 13:00",
  keep: [...IMAGE_KEEP_PRESETS.balanced],
  target: "",
  noTpm: false,
  lastImage: 0,
  lastOk: false,
  storedBytes: 0,
  imageCount: 0,
  drills: { image: { at: 0, ok: false }, boot: { at: 0, ok: false } },
};

const KEEP_PARTS: TranslationKey[] = ["disks.keep.last", "disks.keep.daily", "disks.keep.weekly", "disks.keep.monthly", "disks.keep.yearly"];

// Only the buckets in use are named, so a weekly rule reads as weeks alone.
function keepSentence(t: (key: TranslationKey) => string, keep: KeepCounts): string {
  const parts = keep.flatMap((n, i) => (n > 0 ? [t(KEEP_PARTS[i]).replace("{n}", String(n))] : []));
  return parts.length === 0 ? t("disks.keep.all") : t("disks.keep.summary").replace("{list}", parts.join(", "));
}

// Listing the images counts them on the server too, so onListed lets the page
// read the set's counts again. version lists them anew after an image run.
function ImagesTab({ set, version, onListed, nextHue }: { set: DiskSet; version: number; onListed: () => void; nextHue: () => number }) {
  const { t, lang } = useT();
  const navigate = useNavigate();
  const [images, setImages] = useState<DiskImage[] | null>(null);
  // A list that fails keeps the images shown before, since a set whose
  // storage is away has not lost them.
  const [failed, setFailed] = useState<string | null>(null);
  useEffect(() => {
    listDiskImages(set.id)
      .then((res) => {
        if (!res.ok) throw new Error(res.error);
        setImages(res.images ?? []);
        setFailed(null);
        onListed();
      })
      .catch((err: unknown) => setFailed(err instanceof Error ? err.message : String(err)));
  }, [set.id, version, onListed]);
  return (
    <Card title={t("disks.tab.images")} hint={t("disks.imagesHint")} hueIndex={nextHue()}>
      {failed !== null && (
        <p role="alert" className="mb-2 text-sm text-statusFail">
          {t("disks.imagesFailed").replace("{error}", failed)}
        </p>
      )}
      {!images ? (
        failed === null && <p className="text-sm text-stone-textSub">{t("dashboard.checking")}</p>
      ) : images.length === 0 ? (
        <EmptyState nested glyph={<EmptyArt name="disk" />} title={t("disks.noImageYet")} />
      ) : (
        <ul className="flex flex-col">
          {images.map((image, i) => (
            <li key={image.id} data-image={image.id} className="flex min-h-[50px] flex-wrap items-center gap-x-4 gap-y-2 border-t border-stone-border px-1.5 py-2 first:border-t-0">
              <span className="flex min-w-0 flex-1 basis-48 flex-col gap-0.5">
                <span className="flex flex-wrap items-center gap-2 text-sm font-semibold tabular-nums text-stone-text">
                  {formatRecent(image.at, lang)}
                  {i === 0 && (
                    <Badge tone="active" size="small">
                      {t("disks.newest")}
                    </Badge>
                  )}
                </span>
                <span className="text-xs text-stone-textMuted">{[image.system, t("disks.added").replace("{size}", humanBytes(image.addedBytes))].filter(Boolean).join(" · ")}</span>
              </span>
              <span className="flex flex-wrap items-center gap-2">
                <Button
                  label={t("disks.browse")}
                  labelKey="disks.browse"
                  glyph={<IconEye />}
                  tone="subtle"
                  onClick={() => navigate(`/restore?image=${encodeURIComponent(image.id)}&set=${encodeURIComponent(set.id)}`)}
                />
                <Button
                  label={t("disks.restoreThis")}
                  labelKey="disks.restoreThis"
                  glyph={<IconRestore />}
                  tone="subtle"
                  onClick={() => navigate(`/disks/restore?set=${encodeURIComponent(set.id)}&image=${encodeURIComponent(image.id)}`)}
                />
              </span>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

/**
 * SetForm holds what a set is made of. A stored set saves each change as it
 * is made, as the settings of an entry do; a new one waits for "Create".
 */
function SetForm({
  draft,
  onChange,
  disks,
  locations,
  nextHue,
}: {
  draft: DiskSet;
  onChange: (next: DiskSet) => void;
  disks: Disk[];
  locations: StorageLocation[];
  nextHue: () => number;
}) {
  const { t } = useT();
  const picked = setDisks(draft, disks);
  const linux = picked.find(hasLinux);
  const windows = picked.some((d) => d.os === "windows");
  const locked = picked.some(hasBitLocker);
  const [customKeep, setCustomKeep] = useState(presetOf(draft.keep, IMAGE_KEEP_PRESETS) === "custom");
  const keepMode: KeepMode = customKeep ? "custom" : presetOf(draft.keep, IMAGE_KEEP_PRESETS);
  // Only fixed disks are imaged; sticks and USB cases are what images go
  // back onto.
  const offered = disks.filter((d) => !d.removable && d.bus !== "USB");

  function toggle(id: string) {
    const next = draft.disks.includes(id) ? draft.disks.filter((d) => d !== id) : [...draft.disks, id];
    onChange({ ...draft, disks: next });
  }

  return (
    <>
      <Card title={t("disks.whatTitle")} hint={t("disks.whatHint")} hueIndex={nextHue()}>
        <Rows plain>
          <SettingRow label={t("disks.name")} htmlFor="disk-set-name">
            <input
              id="disk-set-name"
              value={draft.name}
              onChange={(e) => onChange({ ...draft, name: e.target.value })}
              placeholder={t("disks.namePlaceholder")}
              className={`w-80 max-w-full ${FIELD}`}
            />
          </SettingRow>
        </Rows>
        <div role="group" aria-label={t("disks.pickDisks")} className="flex flex-col gap-1" data-spot="disks-picker">
          {offered.map((d) => (
            <DiskRow key={d.id} disk={d} picked={draft.disks.includes(d.id)} onPick={() => toggle(d.id)} />
          ))}
        </div>
        {locked && (
          <Notice dismissKey="disks-bitlocker">
            <span data-spot="disks-bitlocker">{t("disks.bitlockerNotice")}</span>
          </Notice>
        )}
      </Card>

      {linux && (
        <Card title={t("disks.linuxTitle")} hint={t("disks.linuxHint")} hueIndex={nextHue()}>
          <div data-spot="disks-linux-mode" className="flex flex-col gap-3">
            <div role="group" aria-label={t("disks.linuxTitle")} className="flex flex-wrap gap-2">
              {LINUX_MODES.map(({ id, label, glyph: Glyph }) => {
                const needsLvm = id === "block" && !hasLvm(linux);
                return (
                  <Button
                    key={id}
                    label={t(label)}
                    labelKey={label}
                    glyph={<Glyph />}
                    keepLabel
                    tone={draft.linuxMode === id ? "accent" : "neutral"}
                    pressed={draft.linuxMode === id}
                    disabled={needsLvm}
                    title={needsLvm ? t("disks.linux.blockNeedsLvm") : undefined}
                    onClick={() => onChange({ ...draft, linuxMode: id })}
                  />
                );
              })}
            </div>
            <p className="text-sm text-stone-textSub">{t(draft.linuxMode === "block" ? "disks.linux.blockText" : "disks.linux.filesText")}</p>
            {!hasLvm(linux) && <p className="text-sm text-stone-textMuted">{t("disks.linux.blockNeedsLvm")}</p>}
          </div>
        </Card>
      )}

      <Card title={t("disks.whenTitle")} hint={t("disks.whenHint")} hueIndex={nextHue()}>
        <Rows>
          <SettingRow label={t("settings.schedule")} hint={t("disks.scheduleHint")}>
            <PlanButton label={t("settings.schedule")} value={draft.schedule} onChange={(schedule) => onChange({ ...draft, schedule })} modes={PLAN_MODES} />
          </SettingRow>
          <SettingRow label={t("storage.keep.title")} hint={t("disks.keepHint")} note={keepSentence(t, draft.keep)}>
            <Selector
              items={KEEP_MODES.map(({ id, label }) => ({
                id,
                label: t(label),
              }))}
              label={t("storage.keep.title")}
              select="one"
              activation="manual"
              inline
              active={keepMode}
              onChange={(id) => {
                setCustomKeep(id === "custom");
                if (id !== "custom")
                  onChange({
                    ...draft,
                    keep: [...IMAGE_KEEP_PRESETS[id as KeepPreset]],
                  });
              }}
            />
          </SettingRow>
        </Rows>
        {customKeep && (
          <KeepCountFields
            counts={draft.keep}
            disabled={false}
            onCommit={(i, n) =>
              onChange({
                ...draft,
                keep: draft.keep.map((c, at) => (at === i ? n : c)) as KeepCounts,
              })
            }
          />
        )}
      </Card>

      <Card title={t("disks.whereTitle")} hint={t("disks.whereHint")} hueIndex={nextHue()}>
        <LocationButtons
          label={t("disks.whereTitle")}
          items={locations.map((l) => ({ id: l.id, label: l.name, mark: l, title: l.where }))}
          active={new Set([draft.target])}
          onPress={(target) => onChange({ ...draft, target })}
        />
      </Card>

      {windows && (
        <Card title={t("disks.tpmTitle")} hint={t("disks.tpmHint")} hueIndex={nextHue()}>
          <div data-spot="disks-no-tpm">
            <ToggleRow label={t("disks.noTpm")} hint={t("disks.noTpmHint")} checked={draft.noTpm} onChange={(noTpm) => onChange({ ...draft, noTpm })} />
          </div>
        </Card>
      )}
    </>
  );
}

export function DiskSetPage() {
  const { t, lang } = useT();
  const { id = "new" } = useParams();
  const navigate = useNavigate();
  const location = useLocation();
  const { push } = useToast();
  const { data, refused, reload } = useDiskData();
  const progress = useProgress();
  const stored = data?.sets.find((s) => s.id === id);
  const creating = id === "new";
  const [draft, setDraft] = useState<DiskSet | null>(null);
  const running = !!stored && progress[`disks:${stored.name}`]?.active === true;
  const [imagesVersion, setImagesVersion] = useState(0);
  const wasRunning = useRef(false);
  useEffect(() => {
    if (wasRunning.current && !running) {
      reload();
      setImagesVersion((v) => v + 1);
    }
    wasRunning.current = running;
  }, [running, reload]);
  const tab = (new URLSearchParams(location.search).get("tab") as Tab | null) ?? (creating ? "settings" : "images");
  const nextHue = hueCounter();

  useEffect(() => {
    if (!data || draft) return;
    if (stored) setDraft(stored);
    else if (creating)
      setDraft({
        ...NEW_SET,
        target: data.locations[0]?.id ?? "",
        name: t("disks.defaultName"),
      });
  }, [data, stored, creating, draft, t]);

  if (!data || !draft) {
    return (
      <div className={PAGE_SHELL_RESPONSIVE}>
        <PageTitle back="/backups">{t("desktop.navBackup")}</PageTitle>
        <p className="text-sm text-stone-textSub">{t("dashboard.checking")}</p>
      </div>
    );
  }

  async function change(next: DiskSet) {
    setDraft(next);
    if (!creating) await saveDiskSet(next).catch(() => undefined);
  }

  async function create() {
    if (!draft) return;
    const res = await saveDiskSet(draft).catch(() => null);
    if (!res?.ok) {
      push(t("disks.saveFailed"), "fail");
      return;
    }
    push(t("disks.created").replace("{name}", draft.name), "success");
    reload();
    navigate(`/disks/sets/${encodeURIComponent(res.set.id)}`, {
      replace: true,
    });
    setDraft(res.set);
  }

  async function backUp() {
    const res = await backUpDiskSet(draft!.id).catch(() => null);
    push(res?.ok ? t("disks.backupStarted").replace("{name}", draft!.name) : t("containers.backupStartFailed"), res?.ok ? "success" : "fail");
  }

  const disks = setDisks(draft, data.disks);
  // The draft holds what the form edits, the stored set what the runs did.
  const done = stored ?? draft;
  const line = creating
    ? t("disks.newLine")
    : [
        done.lastImage > 0 ? t("disks.lastImage").replace("{when}", formatRecent(done.lastImage, lang)) : t("disks.noImageYet"),
        t("disks.imageCount", done.imageCount),
        done.storedBytes > 0 ? t("disks.stored").replace("{size}", humanBytes(done.storedBytes)) : undefined,
      ]
        .filter(Boolean)
        .join(" · ");
  const missing = !creating && disks.length < draft.disks.length;
  const ready = draft.disks.length > 0 && draft.name.trim() !== "" && draft.target !== "";

  return (
    <div className={PAGE_SHELL_RESPONSIVE}>
      <PageTitle back="/backups">{draft.name || t("disks.newTitle")}</PageTitle>
      <div className="flex flex-col gap-3">
        <div style={hueVars(0) as CSSProperties} className="glim-hue flex flex-wrap items-center gap-x-4 gap-y-3">
          <span className="flex flex-none items-center gap-2">
            <BackButton to="/backups" label={t("desktop.navBackup")} />
            <span className="glim-row-glyph flex h-10 w-10 flex-none items-center justify-center rounded-control bg-stone-surface2 [&_svg]:h-5 [&_svg]:w-5">
              <IconDesktop />
            </span>
          </span>
          <div className="flex min-w-0 flex-1 basis-64 flex-col gap-0.5">
            <span className="min-w-0 text-status font-semibold text-stone-text wrap-anywhere max-md:hidden">{draft.name || t("disks.newTitle")}</span>
            <span className="text-sm text-stone-textMuted">{line}</span>
          </div>
          {!creating && (
            <Badge tone={done.lastImage === 0 ? "warn" : done.lastOk ? "ok" : "fail"}>
              {done.lastImage === 0 ? t("backups.status.notProtected") : done.lastOk ? t("ransomware.protGreen") : t("run.statusFailed")}
            </Badge>
          )}
        </div>
        {refused === "admins-only" && (
          <Note tone="warn" hint={t("disks.refuse.adminsOnlyHint")}>
            {t("disks.refuse.adminsOnly")}
          </Note>
        )}
        {missing && <Note tone="warn">{t("disks.diskMissing")}</Note>}
        {!creating && (
          <div data-spot="disks-tabs" className="mt-2 max-w-xl">
            <Selector
              items={TABS.map(({ id: tabId, label, glyph: Glyph }) => ({
                id: tabId,
                label: t(label),
                icon: <Glyph />,
              }))}
              label={draft.name}
              select="one"
              size="lg"
              fit
              hueOffset={0}
              active={tab}
              onChange={(next) => navigate(`${location.pathname}?tab=${next}`, { replace: true })}
            />
          </div>
        )}
      </div>

      <ImagerCard onReady={reload} />
      {tab === "images" && !creating && <ImagesTab set={draft} version={imagesVersion} onListed={reload} nextHue={nextHue} />}
      {tab === "settings" && <SetForm draft={draft} onChange={(next) => void change(next)} disks={data.disks} locations={data.locations} nextHue={nextHue} />}
      {tab === "verify" && !creating && <DrillCards set={draft} onChanged={(next) => setDraft(next)} nextHue={nextHue} />}

      <PageActions>
        {creating ? (
          <PageAction primary label={t("disks.create")} glyph={<IconSave />} onClick={() => void create()} disabled={!ready} title={ready ? undefined : t("disks.createNeeds")} />
        ) : (
          <>
            <PageAction
              label={t("disks.restoreThis")}
              glyph={<IconRestore />}
              onClick={() => navigate(`/disks/restore?set=${encodeURIComponent(draft.id)}`)}
              disabled={done.lastImage === 0}
            />
            <PageAction primary label={t("containers.backupNow")} glyph={<IconBackupNow />} onClick={() => void backUp()} busy={running} disabled={running} />
          </>
        )}
      </PageActions>
    </div>
  );
}
