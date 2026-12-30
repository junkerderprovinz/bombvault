import { useCallback, useEffect, useState, type CSSProperties } from "react";
import { listItems, type BackupItem, type Settings } from "../../../lib/api";
import { type EntryKind } from "../../../lib/backupEntry";
import { hueVars } from "../../../lib/appearance";
import { useT } from "../../../lib/i18n";
import { offsiteKeptOff } from "../../../lib/offsiteChoice";
import { formatList } from "../../../lib/placement";
import { KIND_LABEL, KindGlyph } from "../../../components/backups/kinds";
import { Button } from "../../../components/Button";
import { EXACT_CADENCE_MODES } from "../../../components/CadenceBuilder";
import { BackupOrderPanel } from "../../../components/containers/BackupOrderPanel";
import { EmptyArt } from "../../../components/emptyArt";
import { Exceptions } from "../../../components/Exceptions";
import { IconSchedules, IconTrash } from "../../../components/navGlyphs";
import { UnitInput } from "../../../components/glim-local/UnitField";
import { PlanButton } from "../../../components/PlanButton";
import { scheduleStatus } from "../../../components/ScheduleBadge";
import { Rows, SettingRow } from "../../../components/storage/rows";
import { VMBackupOrderPanel } from "../../../components/vms/VMBackupOrderPanel";
import { IdleCard } from "../IdleCard";
import { ScheduleMembersWindow } from "../ScheduleMembersWindow";
import { Card, ToggleRow, hueCounter } from "../shared";
import { useSettings } from "../settingsStore";
import { WeekCard } from "../WeekCard";

// autoSaveField reports through a toast, so its two callbacks have nothing to do here.
const ignoreSaveState = () => undefined;
const ignoreSaveError = () => undefined;

type ScheduleKey =
  | "containersSchedule"
  | "vmsSchedule"
  | "flashSchedule"
  | "filesSchedule"
  | "zfsSchedule"
  | "configSchedule";
type OffsiteKey =
  | "containersOffsiteSchedule"
  | "vmsOffsiteSchedule"
  | "flashOffsiteSchedule"
  | "filesOffsiteSchedule"
  | "zfsOffsiteSchedule"
  | "configOffsiteSchedule";

interface Section {
  kind: EntryKind;
  enabled: keyof Settings;
  schedule: ScheduleKey;
  offsite: OffsiteKey;
}

// The order the full backup runs the sections in.
const SECTIONS: Section[] = [
  { kind: "container", enabled: "containersEnabled", schedule: "containersSchedule", offsite: "containersOffsiteSchedule" },
  { kind: "vm", enabled: "vmsEnabled", schedule: "vmsSchedule", offsite: "vmsOffsiteSchedule" },
  { kind: "flash", enabled: "flashEnabled", schedule: "flashSchedule", offsite: "flashOffsiteSchedule" },
  { kind: "files", enabled: "filesEnabled", schedule: "filesSchedule", offsite: "filesOffsiteSchedule" },
  { kind: "zfs", enabled: "zfsEnabled", schedule: "zfsSchedule", offsite: "zfsOffsiteSchedule" },
  { kind: "config", enabled: "configEnabled", schedule: "configSchedule", offsite: "configOffsiteSchedule" },
];

// What a new exception starts from.
const NEW_SECTION_PLAN = "weekly Sun 04:00";
const NEW_COPY_PLAN = "daily 05:00";

// The kinds whose entries each have a switch for the schedule.
const MEMBER_KINDS: EntryKind[] = ["container", "vm", "files", "zfs"];

/** A schedule reaches an entry that exists on the host and is not BombVault itself. */
function schedulable(item: BackupItem): boolean {
  return !item.self && item.installed !== false;
}

/** HealthTimeoutField shows the wait as typed, so a number on its way to 30
 *  can pass through 3, and keeps to the 5 to 3600 the server takes in what it
 *  saves and once the field is left. */
function HealthTimeoutField({ value, label, onChange }: { value: number; label: string; onChange: (n: number) => void }) {
  const { t } = useT();
  const [draft, setDraft] = useState<string | null>(null);
  return (
    <UnitInput
      unit={t("unitFields.unitSec")}
      min={5}
      max={3600}
      value={draft ?? value}
      aria-label={label}
      onChange={(e) => {
        setDraft(e.target.value);
        const n = parseInt(e.target.value, 10);
        if (n > 0) onChange(Math.min(3600, Math.max(5, n)));
      }}
      onBlur={() => setDraft(null)}
      className="rounded-control bg-stone-surface2 px-3 py-1.5 text-sm text-stone-text glim-field-focus"
    />
  );
}

function HookRow({
  label,
  hint,
  value,
  isSet,
  placeholder,
  onChange,
  onClear,
}: {
  label: string;
  hint: string;
  value: string;
  isSet: boolean;
  placeholder: string;
  onChange: (v: string) => void;
  onClear: () => void;
}) {
  const { t } = useT();
  return (
    <SettingRow label={label} hint={hint}>
      {/* A stored command is never sent back, so the field starts blank and
          says it holds one. Blank keeps it; the bin removes it. */}
      <input
        value={value}
        onChange={(e) => onChange(e.target.value)}
        spellCheck={false}
        aria-label={label}
        dir="ltr"
        placeholder={isSet ? t("cloud.secretSet") : placeholder}
        className="w-80 max-w-full rounded-control bg-stone-surface3 px-3 py-1.5 text-start font-mono text-xs text-stone-text glim-field-focus"
      />
      {isSet && (
        <Button label={t("offsite.targets.remove")} labelKey="offsite.targets.remove" glyph={<IconTrash />} variant="icon" glyphOnly onClick={onClear} />
      )}
    </SettingRow>
  );
}

export function SchedulesPage() {
  const { t, lang } = useT();
  const {
    settings,
    containers,
    vms,
    fieldPulse,
    scheduleField,
    scheduleUpdate,
    autoSaveScheduleField,
    schedFieldBusy,
    schedFieldShake,
    autoSaveField,
    mergedFieldBusy,
    mergedFieldShake,
    allTargets,
  } = useSettings();
  const [items, setItems] = useState<BackupItem[]>([]);
  const [members, setMembers] = useState<EntryKind | null>(null);

  const loadItems = useCallback(() => {
    listItems()
      .then((res) => {
        if (res.ok) setItems(res.items ?? []);
      })
      .catch(() => {
        // The entry counts stay empty; the plans above do not depend on them.
      });
  }, []);
  useEffect(loadItems, [loadItems]);

  const nextHue = hueCounter();
  const sections = SECTIONS.filter((s) => settings[s.enabled]);
  const label = (kind: EntryKind) => t(KIND_LABEL[kind]);
  const asException = (s: Section) => ({ id: s.kind, label: label(s.kind), glyph: <KindGlyph kind={s.kind} /> });
  const section = (kind: string) => SECTIONS.find((s) => s.kind === kind)!;

  const fullOn = scheduleStatus(settings.everythingSchedule) !== "off";
  const ownPlans = sections.filter((s) => scheduleStatus(settings[s.schedule]) !== "off");
  const inFull = sections.filter((s) => !ownPlans.includes(s));
  const ownCopies = sections.filter((s) => settings[s.offsite].trim() !== "");
  const fullHue = nextHue();

  return (
    <>
      <WeekCard settings={settings} items={items} hueIndex={nextHue()} />

      <Card title={t("settings.everythingTitle")} hint={t("schedules.fullCardHint")} hueIndex={fullHue}>
        <div>
          <SettingRow
            label={t("schedules.whenRuns")}
            hint={t("schedules.whenRunsHint")}
            note={
              !fullOn
                ? t("schedules.fullOff")
                : inFull.length > 0
                  ? t("schedules.includes").replace("{sections}", formatList(lang, inFull.map((s) => label(s.kind))))
                  : t("schedules.fullAllOwn")
            }
          >
            <PlanButton
              label={t("settings.everythingTitle")}
              value={settings.everythingSchedule}
              onChange={(v) => scheduleField("everythingSchedule", v)}
              hueIndex={fullHue}
            />
          </SettingRow>
          <div className="py-3">
            <ToggleRow
              label={t("settings.catchUpMissed")}
              hint={t("settings.catchUpMissedHint")}
              checked={settings.catchUpMissed}
              onChange={(v) => void autoSaveScheduleField("catchUpMissed", v)}
              disabled={schedFieldBusy.catchUpMissed}
              shakeNonce={schedFieldShake.catchUpMissed}
              pulseNonce={fieldPulse.catchUpMissed}
            />
          </div>
        </div>
        <Rows>
          <HookRow
            label={t("schedules.hookPre")}
            hint={t("schedules.hookPreHint")}
            value={settings.everythingPreHook}
            isSet={settings.everythingPreHookSet}
            placeholder="/boot/config/scripts/before.sh"
            onChange={(v) => scheduleUpdate({ everythingPreHook: v })}
            onClear={() => scheduleUpdate({ everythingPreHook: "", everythingPreHookClear: true })}
          />
          <HookRow
            label={t("schedules.hookPost")}
            hint={t("schedules.hookPostHint")}
            value={settings.everythingPostHook}
            isSet={settings.everythingPostHookSet}
            placeholder="/boot/config/scripts/after.sh"
            onChange={(v) => scheduleUpdate({ everythingPostHook: v })}
            onClear={() => scheduleUpdate({ everythingPostHook: "", everythingPostHookClear: true })}
          />
        </Rows>
      </Card>

      {sections.length > 0 &&
        (() => {
          const hue = nextHue();
          return (
            <Card
              title={t("schedules.plans")}
              hint={`${t("schedules.plansCardHint")} ${t(
                !fullOn ? "schedules.plansRuleFullOff" : ownPlans.length > 0 ? "schedules.plansRuleOthers" : "schedules.plansRuleAll"
              )}`}
              hueIndex={hue}
            >
              <Exceptions
                label={t("schedules.plans")}
                taken={ownPlans.map(asException)}
                free={inFull.map(asException)}
                emptyGlyph={<EmptyArt name="calendar" />}
                emptyTitle={t("hostSnap.plans.none")}
                control={(kind) => (
                  <PlanButton
                    label={label(kind as EntryKind)}
                    value={settings[section(kind).schedule]}
                    onChange={(v) => scheduleField(section(kind).schedule, v)}
                    hueIndex={hue}
                  />
                )}
                onAdd={(kind) => scheduleField(section(kind).schedule, NEW_SECTION_PLAN)}
                onRemove={(kind) => scheduleField(section(kind).schedule, "off")}
              />
            </Card>
          );
        })()}

      {sections.length > 0 &&
        !offsiteKeptOff(settings, allTargets) &&
        (() => {
          const hue = nextHue();
          return (
            <Card
              title={t("schedules.offsite")}
              hint={t(ownCopies.length > 0 ? "schedules.offsiteRuleOthers" : "schedules.offsiteRuleAll")}
              hueIndex={hue}
            >
              <Exceptions
                label={t("schedules.offsite")}
                taken={ownCopies.map(asException)}
                free={sections.filter((s) => !ownCopies.includes(s)).map(asException)}
                emptyGlyph={<EmptyArt name="calendar" />}
                emptyTitle={t("hostSnap.plans.none")}
                control={(kind) => (
                  <PlanButton
                    label={`${t("schedules.offsite")}: ${label(kind as EntryKind)}`}
                    value={settings[section(kind).offsite]}
                    onChange={(v) => scheduleField(section(kind).offsite, v)}
                    modes={EXACT_CADENCE_MODES}
                    hueIndex={hue}
                  />
                )}
                onAdd={(kind) => scheduleField(section(kind).offsite, NEW_COPY_PLAN)}
                onRemove={(kind) => scheduleField(section(kind).offsite, "")}
              />
            </Card>
          );
        })()}

      <Card title={t("schedules.entries")} hint={t("schedules.entriesHint")} hueIndex={nextHue()}>
        <Rows>
          {sections
            .filter((s) => MEMBER_KINDS.includes(s.kind))
            .map((s, i) => {
              const list = items.filter((item) => item.kind === s.kind && schedulable(item));
              return (
                <div key={s.kind} data-kind={s.kind} className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3 last:pb-0">
                  <span className="flex min-w-0 flex-col gap-0.5">
                    <span className="flex items-center gap-2 text-sm text-stone-text">
                      <span className="glim-hue inline-flex text-accentGlyph" style={hueVars(i) as CSSProperties}>
                        <KindGlyph kind={s.kind} />
                      </span>
                      {label(s.kind)}
                    </span>
                    <span className="text-xs text-stone-textMuted">
                      {t("schedules.scheduledCount")
                        .replace("{n}", String(list.filter((item) => item.included).length))
                        .replace("{m}", String(list.length))}
                    </span>
                  </span>
                  <Button
                    label={t("schedules.entriesButton")}
                    labelKey="schedules.entriesButton"
                    glyph={<IconSchedules />}
                    onClick={() => setMembers(s.kind)}
                  />
                </div>
              );
            })}
        </Rows>
      </Card>

      {(settings.containersEnabled || settings.vmsEnabled) && (
        <div id="order" className="scroll-mt-6">
          <Card title={t("schedules.order")} hint={t("schedules.orderHint")} hueIndex={nextHue()}>
            {settings.containersEnabled && <BackupOrderPanel containers={containers} t={t} heading={t("nav.containers")} />}
            {settings.vmsEnabled && <VMBackupOrderPanel vms={vms} t={t} heading={t("nav.vms")} />}
            {settings.containersEnabled && (
              <div className="flex flex-col gap-3">
                <ToggleRow
                  label={t("settings.restartHealthWait")}
                  hint={t("settings.restartHealthWaitHint")}
                  checked={settings.restartHealthWait}
                  onChange={(v) => void autoSaveScheduleField("restartHealthWait", v)}
                  disabled={schedFieldBusy.restartHealthWait}
                  shakeNonce={schedFieldShake.restartHealthWait}
                  pulseNonce={fieldPulse.restartHealthWait}
                />
                {settings.restartHealthWait && (
                  <div className="ps-4">
                    <SettingRow label={t("settings.restartHealthTimeoutLabel")} hint={t("settings.restartHealthTimeoutHint")} compact>
                      <HealthTimeoutField
                        value={settings.restartHealthTimeoutSec}
                        label={t("settings.restartHealthTimeoutLabel")}
                        onChange={(n) => scheduleField("restartHealthTimeoutSec", n)}
                      />
                    </SettingRow>
                  </div>
                )}
              </div>
            )}
          </Card>
        </div>
      )}

      {settings.containersEnabled && (
        <Card title={t("nav.containers")} hueIndex={nextHue()}>
          <ToggleRow
            label={t("settings.containerSnapshots")}
            hint={t("settings.containerSnapshotsHint")}
            checked={settings.containerSnapshots}
            onChange={(v) => void autoSaveField("containerSnapshots", v, ignoreSaveState, ignoreSaveError)}
            disabled={mergedFieldBusy.containerSnapshots}
            shakeNonce={mergedFieldShake.containerSnapshots}
            pulseNonce={fieldPulse.containerSnapshots}
            newId="schedule-snapshot"
          />
          <ToggleRow
            label={t("settings.stacksTogether")}
            hint={t("settings.stacksTogetherHint")}
            checked={settings.stacksTogether}
            onChange={(v) => void autoSaveField("stacksTogether", v, ignoreSaveState, ignoreSaveError)}
            disabled={mergedFieldBusy.stacksTogether}
            shakeNonce={mergedFieldShake.stacksTogether}
            pulseNonce={fieldPulse.stacksTogether}
            newId="stacks-together"
          />
          <ToggleRow
            label={t("settings.includeNewContainers")}
            hint={t("settings.includeNewContainersHint")}
            checked={settings.includeNewContainers}
            onChange={(v) => void autoSaveField("includeNewContainers", v, ignoreSaveState, ignoreSaveError)}
            disabled={mergedFieldBusy.includeNewContainers}
            shakeNonce={mergedFieldShake.includeNewContainers}
            pulseNonce={fieldPulse.includeNewContainers}
            newId="new-containers"
          />
          <ToggleRow
            label={t("settings.updateEveryContainer")}
            hint={t("settings.updateEveryContainerHint")}
            checked={settings.updateContainersAfterBackup}
            onChange={(v) => void autoSaveField("updateContainersAfterBackup", v, ignoreSaveState, ignoreSaveError)}
            disabled={mergedFieldBusy.updateContainersAfterBackup}
            shakeNonce={mergedFieldShake.updateContainersAfterBackup}
            pulseNonce={fieldPulse.updateContainersAfterBackup}
          />
          <ToggleRow
            label={t("settings.pruneImageAfterUpdate")}
            hint={t("settings.pruneImageAfterUpdateHint")}
            checked={settings.pruneImageAfterUpdate}
            onChange={(v) => void autoSaveField("pruneImageAfterUpdate", v, ignoreSaveState, ignoreSaveError)}
            disabled={mergedFieldBusy.pruneImageAfterUpdate}
            shakeNonce={mergedFieldShake.pruneImageAfterUpdate}
            pulseNonce={fieldPulse.pruneImageAfterUpdate}
          />
          <ToggleRow
            label={t("settings.reconcileUnraidStatus")}
            hint={t("settings.reconcileUnraidStatusHint")}
            checked={settings.reconcileUnraidUpdateStatus}
            onChange={(v) => void autoSaveField("reconcileUnraidUpdateStatus", v, ignoreSaveState, ignoreSaveError)}
            disabled={mergedFieldBusy.reconcileUnraidUpdateStatus}
            shakeNonce={mergedFieldShake.reconcileUnraidUpdateStatus}
            pulseNonce={fieldPulse.reconcileUnraidUpdateStatus}
          />
        </Card>
      )}

      {settings.containersEnabled && <IdleCard t={t} hueIndex={nextHue()} />}

      {members && (
        <ScheduleMembersWindow
          kind={members}
          items={items.filter((item) => item.kind === members && schedulable(item))}
          onChanged={loadItems}
          onClose={() => setMembers(null)}
        />
      )}
    </>
  );
}
