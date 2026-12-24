// The schedules of the server's own snapshots. Every change is saved as it is
// made; a plan keeps what it takes snapshots of, so changing that is a new plan.
import { useEffect, useMemo, useRef, useState } from "react";
import { watchButtonRowFit } from "@glimstone/core";
import { ListCard } from "@glimstone/react/ListCard";
import { Button } from "../../components/Button";
import { ConfirmButton } from "../../components/ConfirmButton";
import { CadenceBuilder, ALL_CADENCE_MODES } from "../../components/CadenceBuilder";
import { Note } from "../../components/entry/Note";
import { NumberField } from "../../components/NumberField";
import { cadenceLabel } from "../../components/ScheduleBadge";
import { SelectField } from "../../components/SelectField";
import { IconAdd, IconBackupNow, IconTrash } from "../../components/Sidebar";
import { Rows, SettingRow } from "../../components/storage/rows";
import { Toggle } from "../../components/Toggle";
import {
  addHostSnapshotPlan,
  deleteHostSnapshotPlan,
  listHostSnapshotPlans,
  listHostSnapshots,
  openedAsPairedPhone,
  runHostSnapshotPlan,
  updateHostSnapshotPlan,
  type HostSnapPlan,
  type HostSnapPlanInput,
  type HostSnapSource,
} from "../../lib/api";
import { codeKey, KIND_LABEL, needsQcow2, sourceKey, sourceLabel } from "../../lib/hostSnapshots";
import { useT } from "../../lib/i18n";
import { relativeTime } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { useOwnLogin } from "../../lib/useOwnLogin";
import { InstanceWindow } from "../instances/InstanceWindow";
import { Card } from "./shared";

const KEEP_SAVE_MS = 600;

const FIELD = "rounded-control bg-stone-surface2 text-stone-text text-sm px-3 py-1.5 glim-field-focus";

const NEW_PLAN = { cadence: "daily 03:00", keep: 7, recursive: false, skipAsleep: true };

const keepAllowed = (n: number) => n >= 1 && n <= 1000;

function input(p: HostSnapPlan): HostSnapPlanInput {
  return {
    kind: p.kind,
    fs: p.fs,
    source: p.source,
    cadence: p.cadence,
    keep: p.keep,
    recursive: p.recursive,
    skipAsleep: p.skipAsleep,
    enabled: p.enabled,
  };
}

/** usePlans holds the plans as the server last answered. */
function usePlans() {
  const [plans, setPlans] = useState<HostSnapPlan[] | null>(null);
  useEffect(() => {
    if (openedAsPairedPhone()) return;
    let live = true;
    listHostSnapshotPlans()
      .then((res) => live && setPlans(res.ok ? (res.plans ?? []) : []))
      .catch(() => live && setPlans([]));
    return () => {
      live = false;
    };
  }, []);
  return { plans, setPlans };
}

/** useSources reads the host for what a new plan can take snapshots of, only
 *  once the window that asks for it opens, since a read reaches every pool. */
function useSources(): HostSnapSource[] | null {
  const [sources, setSources] = useState<HostSnapSource[] | null>(null);
  useEffect(() => {
    let live = true;
    listHostSnapshots()
      .then((res) => live && setSources(res.ok ? (res.sources ?? []) : []))
      .catch(() => live && setSources([]));
    return () => {
      live = false;
    };
  }, []);
  return sources;
}

function lastRunLine(p: HostSnapPlan, t: ReturnType<typeof useT>["t"]): string {
  if (p.lastRunAt === 0) return t("hostSnap.plans.never");
  const result = p.lastCode === "ok" ? t("hostSnap.plans.lastOk", Number(p.lastDetail) || 0) : t(codeKey(p.lastCode));
  return t("hostSnap.plans.lastRun").replace("{age}", relativeTime(t, p.lastRunAt)).replace("{result}", () => result);
}

type PlanSettings = Pick<HostSnapPlan, "cadence" | "keep" | "recursive" | "skipAsleep">;

/** PlanFields are what a schedule can be set to, for a new one and for one
 *  being edited. */
function PlanFields({
  kind,
  settings,
  onChange,
}: {
  kind: HostSnapPlan["kind"];
  settings: PlanSettings;
  onChange: (patch: Partial<PlanSettings>) => void;
}) {
  const { t } = useT();
  const toggle = (name: string, checked: boolean, change: (v: boolean) => void, hint?: string) => (
    <SettingRow label={name} hint={hint} narrow>
      <Toggle hideLabel label={name} checked={checked} onChange={change} />
    </SettingRow>
  );
  return (
    <>
      <div className="py-3 first:pt-0">
        <CadenceBuilder
          label={t("hostSnap.plans.when")}
          inline
          row
          value={settings.cadence}
          modes={ALL_CADENCE_MODES.filter((m) => m !== "off")}
          onChange={(cadence) => {
            if (cadence !== settings.cadence && cadence !== "off" && cadence !== "") onChange({ cadence });
          }}
        />
      </div>
      <SettingRow label={t("hostSnap.plans.keep")} narrow>
        <NumberField
          min={1}
          max={1000}
          value={settings.keep}
          aria-label={t("hostSnap.plans.keep")}
          onChange={(e) => onChange({ keep: Number(e.target.value) })}
          wrapperClassName="w-28"
          className={`w-full ${FIELD}`}
        />
      </SettingRow>
      {kind === "zfs" && toggle(t("hostSnap.create.recursive"), settings.recursive, (recursive) => onChange({ recursive }))}
      {kind !== "vm" &&
        toggle(t("hostSnap.plans.skipAsleep"), settings.skipAsleep, (skipAsleep) => onChange({ skipAsleep }), t("hostSnap.plans.skipAsleepHint"))}
    </>
  );
}

function PlanRow({
  plan,
  onChange,
  onRemove,
}: {
  plan: HostSnapPlan;
  onChange: (next: HostSnapPlan) => void;
  onRemove: () => void;
}) {
  const { t } = useT();
  const [editing, setEditing] = useState(false);
  const { push } = useToast();
  const ownLogin = useOwnLogin();
  const [keep, setKeep] = useState(plan.keep);
  const [running, setRunning] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  // The plan as the server last answered for this row. A save that fires
  // after a pause or waits for the one before it lays its change on this, not
  // on the plan of the render that scheduled it.
  const latest = useRef(plan);
  const saves = useRef(Promise.resolve());
  const label = `${t(KIND_LABEL[plan.kind])}: ${sourceLabel(plan.kind, plan.fs, plan.source, t)}`;

  function show(next: HostSnapPlan) {
    latest.current = next;
    onChange(next);
  }

  function save(patch: Partial<HostSnapPlan>) {
    saves.current = saves.current.then(async () => {
      try {
        const res = await updateHostSnapshotPlan(plan.id, input({ ...latest.current, ...patch }));
        if (res.ok && res.plan) show(res.plan);
        else if (!ownLogin.handled(res)) push(t(codeKey(res.code)), "fail");
      } catch {
        push(t("common.saveFailed"), "fail");
      }
    });
  }

  function changeKeep(n: number) {
    setKeep(n);
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => {
      if (keepAllowed(n)) save({ keep: n });
    }, KEEP_SAVE_MS);
  }

  async function runNow() {
    setRunning(true);
    try {
      const res = await runHostSnapshotPlan(plan.id);
      if (!res.ok) {
        if (!ownLogin.handled(res)) push(t(codeKey(res.code)), "fail");
      } else if (res.result?.code === "ok") {
        push(t("hostSnap.plans.ran").replace("{source}", () => label), "success");
      } else {
        push(t(codeKey(res.result?.code)), res.result?.code === "skipped-asleep" ? "warn" : "fail");
      }
      const was = latest.current;
      show({ ...was, lastRunAt: Math.floor(Date.now() / 1000), lastCode: res.result?.code ?? was.lastCode, lastDetail: String(res.result?.removed.length ?? 0) });
    } catch {
      push(t("hostSnap.code.failed"), "fail");
    } finally {
      setRunning(false);
    }
  }

  const summary = [plan.enabled ? cadenceLabel(plan.cadence, t) : t("jobs.notScheduled"), `${t("hostSnap.plans.keep")}: ${plan.keep}`].join(" · ");

  return (
    <li className="flex flex-col gap-3 rounded-card bg-stone-surface2 p-4">
      <div className="flex items-start justify-between gap-4">
        <div data-plan-head className="flex min-w-0 flex-col gap-0.5">
          <span dir="ltr" className="text-start text-sm font-semibold text-stone-text wrap-anywhere">
            {label}
          </span>
          <span className="text-xs text-stone-textMuted">{summary}</span>
        </div>
        <Toggle
          hideLabel
          label={t("hostSnap.plans.enabled")}
          checked={plan.enabled}
          onChange={(v) => save({ enabled: v })}
          className="mt-0.5 pointer-coarse:-mt-1"
        />
      </div>
      <div className="flex flex-wrap items-center justify-end gap-2">
        <span className="min-w-0 flex-1 basis-48 text-xs text-stone-textMuted">{lastRunLine(plan, t)}</span>
        <div ref={watchButtonRowFit} className="glim-button-row min-w-0 gap-2">
          <Button label={t("common.edit")} labelKey="common.edit" tone="neutral" onClick={() => setEditing(true)} />
          <Button
            label={t("hostSnap.plans.runNow")}
            labelKey="hostSnap.plans.runNow"
            glyph={<IconBackupNow />}
            tone="neutral"
            busy={running}
            disabled={running}
            onClick={() => void runNow()}
          />
          <ConfirmButton
            label={t("hostSnap.plans.remove")}
            labelKey="hostSnap.plans.remove"
            verb="remove"
            warning={t("hostSnap.plans.removeWarn").replace("{source}", () => sourceLabel(plan.kind, plan.fs, plan.source, t))}
            glyph={<IconTrash />}
            tone="neutral"
            onConfirm={onRemove}
          />
        </div>
      </div>
      {editing && (
        <InstanceWindow
          title={t("common.editTitle").replace("{name}", () => label)}
          onClose={() => setEditing(false)}
          footer={<Button label={t("common.done")} labelKey="common.done" tone="accent" onClick={() => setEditing(false)} />}
        >
          <Rows>
            <PlanFields
              kind={plan.kind}
              settings={{ ...plan, keep }}
              onChange={({ keep: n, ...patch }) => (n === undefined ? save(patch) : changeKeep(n))}
            />
          </Rows>
        </InstanceWindow>
      )}
      {ownLogin.dialog}
    </li>
  );
}

function AddPlanWindow({
  onAdded,
  onClose,
}: {
  onAdded: (p: HostSnapPlan) => void;
  onClose: () => void;
}) {
  const { t } = useT();
  const ownLogin = useOwnLogin();
  const sources = useSources();
  const options = useMemo(
    () =>
      (sources ?? [])
        .filter((s) => s.canCreate)
        .map((s) => ({ value: sourceKey(s.kind, s.fs, s.source), label: `${t(KIND_LABEL[s.kind])}: ${sourceLabel(s.kind, s.fs, s.source, t)}`, src: s })),
    [sources, t]
  );
  const [chosen, setPicked] = useState("");
  const picked = chosen || (options[0]?.value ?? "");
  const [settings, setSettings] = useState<PlanSettings>(NEW_PLAN);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<string | null>(null);
  const src = options.find((o) => o.value === picked)?.src;

  async function add() {
    if (!src) return;
    setBusy(true);
    setRefusal(null);
    try {
      const res = await addHostSnapshotPlan({
        kind: src.kind,
        fs: src.fs ?? "",
        source: src.source,
        ...settings,
        enabled: true,
      });
      if (res.ok && res.plan) {
        onAdded(res.plan);
        return;
      }
      if (!ownLogin.handled(res)) setRefusal(t(codeKey(res.code)));
    } catch {
      setRefusal(t("hostSnap.code.failed"));
    } finally {
      setBusy(false);
    }
  }

  return (
    <InstanceWindow
      title={t("hostSnap.plans.add")}
      closeOnBackdrop={false}
      onClose={onClose}
      footer={
        <>
          <Button label={t("common.cancel")} labelKey="common.cancel" tone="subtle" onClick={onClose} />
          <Button
            label={t("hostSnap.plans.add")}
            labelKey="hostSnap.plans.add"
            glyph={<IconAdd />}
            tone="accent"
            disabled={!src || busy || !keepAllowed(settings.keep)}
            busy={busy}
            onClick={() => void add()}
          />
        </>
      }
    >
      {sources === null ? null : options.length === 0 ? (
        <Note>{t("hostSnap.plans.noSources")}</Note>
      ) : (
        <Rows>
          <SettingRow label={t("hostSnap.create.source")}>
            <SelectField value={picked} onChange={setPicked} options={options} label={t("hostSnap.create.source")} wrap className={FIELD} />
          </SettingRow>
          {src && <PlanFields kind={src.kind} settings={settings} onChange={(patch) => setSettings((s) => ({ ...s, ...patch }))} />}
        </Rows>
      )}
      {sources && needsQcow2(sources).length > 0 && (
        <Note>{t("hostSnap.create.needsQcow2").replace("{names}", () => needsQcow2(sources).join(", "))}</Note>
      )}
      {refusal && (
        <div role="alert">
          <Note tone="fail">{refusal}</Note>
        </div>
      )}
      {ownLogin.dialog}
    </InstanceWindow>
  );
}

/** SnapshotPlansCard lists the schedules, each with its cadence and keep. */
export function SnapshotPlansCard({ hueIndex }: { hueIndex: number }) {
  const { t } = useT();
  const { push } = useToast();
  const ownLogin = useOwnLogin();
  const { plans, setPlans } = usePlans();
  const [adding, setAdding] = useState(false);

  async function remove(p: HostSnapPlan) {
    try {
      const res = await deleteHostSnapshotPlan(p.id);
      if (res.ok) setPlans((prev) => (prev ?? []).filter((x) => x.id !== p.id));
      else if (!ownLogin.handled(res)) push(t(codeKey(res.code)), "fail");
    } catch {
      push(t("hostSnap.code.failed"), "fail");
    }
  }

  if (openedAsPairedPhone()) {
    return (
      <Card title={t("hostSnap.plans.title")} hint={t("hostSnap.plans.hint")} hueIndex={hueIndex} newId="settings-snapshots">
        <Note>{t("hostSnap.pairedOnly")}</Note>
      </Card>
    );
  }

  return (
    <div data-new="settings-snapshots">
      <ListCard
        title={t("hostSnap.plans.title")}
        hint={t("hostSnap.plans.hint")}
        hueIndex={hueIndex}
        empty={plans?.length === 0}
        emptyTitle={t("hostSnap.plans.none")}
        addLabel={t("hostSnap.plans.add")}
        onAdd={() => setAdding(true)}
      >
        {plans && (
          <ul aria-label={t("hostSnap.plans.title")} className="m-0 flex list-none flex-col gap-4 p-0">
            {plans.map((p) => (
              <PlanRow
                key={p.id}
                plan={p}
                onChange={(next) => setPlans((prev) => (prev ?? []).map((x) => (x.id === next.id ? next : x)))}
                onRemove={() => void remove(p)}
              />
            ))}
          </ul>
        )}
      </ListCard>
      {adding && (
        <AddPlanWindow
          onClose={() => setAdding(false)}
          onAdded={(p) => {
            setAdding(false);
            setPlans((prev) => [...(prev ?? []), p]);
          }}
        />
      )}
      {ownLogin.dialog}
    </div>
  );
}
