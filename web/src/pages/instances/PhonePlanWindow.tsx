import { useCallback, useEffect, useState, type ReactNode } from "react";
import { EmptyState } from "@glimstone/react/EmptyState";

import { Button } from "../../components/Button";
import { Checkbox } from "../../components/Checkbox";
import type { CadenceMode } from "../../components/CadenceBuilder";
import { IconConfirm } from "../../components/glyphs";
import { UnitInput } from "../../components/glim-local/UnitField";
import { PlanButton } from "../../components/PlanButton";
import { Rows, SettingRow } from "../../components/storage/rows";
import { Toggle } from "../../components/Toggle";
import { ApiError, getPhonePlan, PHONE_PLAN_MOVED, wantPhonePlan, withdrawPhonePlan, type PhonePlan, type PhonePlanSettings } from "../../lib/api";
import { toggled } from "../../lib/androidApps";
import { useT, type TranslationKey } from "../../lib/i18n";
import { relativeTime } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { InstanceWindow, WindowSection, WindowTabs } from "./InstanceWindow";
import type { Instance } from "./instancesModel";

const REFRESH_MS = 15_000;

const PLAN_MODES: CadenceMode[] = ["daily", "weekly", "everyN", "hours"];

const NEED_KEY: Record<string, TranslationKey> = {
  sms: "phonePlan.sms",
  calls: "phonePlan.calls",
  contacts: "phonePlan.contacts",
  calendar: "phonePlan.calendar",
  files: "nav.files",
};

const REFUSED_KEY: Record<string, TranslationKey> = {
  changed: "phonePlan.refusedChanged",
  missing: "phonePlan.refusedMissing",
};

/** PhonePlanWindow changes when a paired phone backs up and what goes in. The
 *  phone fetches the change itself, so the window says how far the last one got. */
export function PhonePlanWindow({ instance, onClose }: { instance: Instance; onClose: () => void }) {
  const { t } = useT();
  const { push } = useToast();
  const { memberId, name } = instance;
  const [plan, setPlan] = useState<PhonePlan | null>();
  const [failed, setFailed] = useState(false);
  const [draft, setDraft] = useState<PhonePlanSettings | null>(null);
  const [tab, setTab] = useState("when");
  const [query, setQuery] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const res = await getPhonePlan(memberId);
      setPlan(res.plan ?? null);
      setFailed(false);
    } catch {
      setFailed(true);
    }
  }, [memberId]);

  useEffect(() => {
    if (draft) return;
    void load();
    const timer = window.setInterval(() => void load(), REFRESH_MS);
    return () => window.clearInterval(timer);
  }, [load, draft]);

  async function send(call: () => Promise<unknown>, done?: TranslationKey) {
    setBusy(true);
    try {
      await call();
      if (done) push(t(done), "success");
      setDraft(null);
    } catch (err) {
      if (err instanceof ApiError && err.code === PHONE_PLAN_MOVED) {
        push(t("phonePlan.moved"), "fail");
        setDraft(null);
      } else {
        push(err instanceof Error ? err.message : t("settings.error"), "fail");
      }
    } finally {
      setBusy(false);
      void load();
    }
  }

  const settings = draft ?? plan?.wanted?.settings ?? plan?.settings;
  const change = (patch: Partial<PhonePlanSettings>) => settings && setDraft({ ...settings, ...patch });

  return (
    <InstanceWindow
      title={name}
      hint={t(plan === null ? "phonePlan.offHint" : "phonePlan.hint")}
      facts={plan ? t("phonePlan.heard").replace("{when}", () => relativeTime(t, plan.reportedAt)) : undefined}
      closeOnBackdrop={draft === null}
      onClose={onClose}
      footer={
        <>
          <Button label={t("common.close")} labelKey="common.close" tone="neutral" onClick={onClose} />
          {plan && (
            <Button
              label={t("settings.save")}
              labelKey="settings.save"
              glyph={<IconConfirm />}
              tone="accent"
              disabled={!draft || busy}
              busy={busy}
              onClick={() => draft && void send(() => wantPhonePlan(memberId, plan.state, draft), "phonePlan.saved")}
            />
          )}
        </>
      }
    >
      {plan === undefined && failed && <p className="text-sm text-statusFail">{t("phonePlan.loadError")}</p>}
      {plan === null && <EmptyState nested art="empty" title={t("phonePlan.offTitle")} />}
      {plan && settings && (
        <>
          <PlanStatus plan={plan} disabled={busy} onWithdraw={() => void send(() => withdrawPhonePlan(memberId))} />
          <WindowTabs
            label={name}
            active={tab}
            onChange={setTab}
            items={[
              { id: "when", label: t("settings.schedule") },
              { id: "what", label: t("phonePlan.what") },
            ]}
          >
            {tab === "when" ? (
              <>
                <WindowSection title={t("settings.schedule")} hueIndex={0}>
                  <Rows>
                    <SettingRow label={t("phonePlan.mainPlan")}>
                      <PlanButton
                        label={t("phonePlan.mainPlan")}
                        value={settings.on ? settings.cadence : ""}
                        modes={["off", ...PLAN_MODES]}
                        onChange={(next) => change(next === "off" ? { on: false } : { on: true, cadence: next })}
                        hueIndex={0}
                      />
                    </SettingRow>
                    {(settings.plans ?? []).map((p) => {
                      const label = plan.choices.plans?.find((c) => c.id === p.id)?.name ?? p.id;
                      return (
                        <SettingRow key={p.id} label={label}>
                          <PlanButton
                            label={label}
                            value={p.cadence}
                            modes={PLAN_MODES}
                            onChange={(cadence) => change({ plans: settings.plans?.map((q) => (q.id === p.id ? { ...q, cadence } : q)) })}
                            hueIndex={0}
                          />
                        </SettingRow>
                      );
                    })}
                  </Rows>
                </WindowSection>
                <WindowSection title={t("android.cond.title")} hint={t("android.cond.hint")} hueIndex={1}>
                  <Rows>
                    <SwitchRow label={t("android.cond.charging")} checked={settings.onlyCharging} onChange={(onlyCharging) => change({ onlyCharging })} />
                    <SwitchRow label={t("android.cond.wifi")} checked={settings.onlyWifi} onChange={(onlyWifi) => change({ onlyWifi })} />
                    <SettingRow label={t("android.cond.battery")} htmlFor="phone-plan-battery" compact>
                      <UnitInput
                        id="phone-plan-battery"
                        unit="%"
                        min={0}
                        max={100}
                        value={settings.minBattery}
                        className="rounded-control bg-stone-surface2 px-3 py-1.5 text-sm text-stone-text glim-field-focus"
                        onChange={(e) => change({ minBattery: Math.min(100, Math.max(0, Math.round(Number(e.target.value)) || 0)) })}
                      />
                    </SettingRow>
                  </Rows>
                </WindowSection>
              </>
            ) : (
              <Selection plan={plan} settings={settings} change={change} query={query} setQuery={setQuery} />
            )}
          </WindowTabs>
        </>
      )}
    </InstanceWindow>
  );
}

function SwitchRow({ label, hint, checked, onChange }: { label: string; hint?: string; checked: boolean; onChange: (on: boolean) => void }) {
  return (
    <SettingRow label={label} hint={hint} narrow>
      <Toggle checked={checked} onChange={onChange} label={label} hideLabel />
    </SettingRow>
  );
}

/** How far the last change got, and what the phone still waits for. */
function PlanStatus({ plan, disabled, onWithdraw }: { plan: PhonePlan; disabled: boolean; onWithdraw: () => void }) {
  const { t, lang } = useT();
  const { wanted, outcome } = plan;
  const needs = (plan.needs ?? []).flatMap((n) => (NEED_KEY[n] ? [t(NEED_KEY[n])] : []));
  const ago = (at: number) => relativeTime(t, at);
  return (
    <div className="empty:hidden" role="status">
      {(wanted || outcome || needs.length > 0) && (
        <Rows>
          {wanted ? (
            <SettingRow label={t("phonePlan.waiting")} hint={t("phonePlan.waitingHint")} note={ago(wanted.at)}>
              <Button label={t("phonePlan.withdraw")} labelKey="phonePlan.withdraw" tone="neutral" disabled={disabled} onClick={onWithdraw} />
            </SettingRow>
          ) : (
            outcome && (
              <SettingRow
                label={t(outcome.result === "taken" ? "phonePlan.taken" : (REFUSED_KEY[outcome.reason ?? ""] ?? "phonePlan.refused"))}
                note={ago(outcome.at)}
              />
            )
          )}
          {needs.length > 0 && <SettingRow label={t("phonePlan.needs").replace("{list}", () => new Intl.ListFormat(lang, { type: "conjunction" }).format(needs))} />}
        </Rows>
      )}
    </div>
  );
}

function Selection({
  plan,
  settings,
  change,
  query,
  setQuery,
}: {
  plan: PhonePlan;
  settings: PhonePlanSettings;
  change: (patch: Partial<PhonePlanSettings>) => void;
  query: string;
  setQuery: (q: string) => void;
}) {
  const { t } = useT();
  const { choices } = plan;
  const records = settings.records ?? [];
  const accounts = settings.accounts ?? [];
  const folders = settings.folders ?? [];
  const excluded = settings.excluded ?? [];
  const q = query.trim().toLowerCase();
  const apps = (choices.apps ?? []).filter((a) => q === "" || a.label.toLowerCase().includes(q) || a.package.includes(q));
  const allIn = apps.length > 0 && apps.every((a) => !excluded.includes(a.package));
  // A folder picked on the phone can lie deeper than those it offers.
  const allFolders = [...new Set([...(choices.folders ?? []), ...folders])].sort((a, b) => a.localeCompare(b));

  function takeShown() {
    const shown = apps.map((a) => a.package);
    const others = excluded.filter((p) => !shown.includes(p));
    change({ excluded: allIn ? [...others, ...shown] : others });
  }

  const rows: ReactNode[] = (choices.records ?? []).flatMap((r) => {
    const label = NEED_KEY[r];
    if (!label) return [];
    const row = <SwitchRow key={r} label={t(label)} checked={records.includes(r)} onChange={() => change({ records: toggled(records, r) })} />;
    if (!records.includes(r) || !choices.accounts?.includes(r)) return [row];
    return [
      row,
      <SwitchRow
        key={`${r}-accounts`}
        label={`${t(label)}: ${t("phonePlan.accounts")}`}
        hint={t("phonePlan.accountsHint")}
        checked={accounts.includes(r)}
        onChange={() => change({ accounts: toggled(accounts, r) })}
      />,
    ];
  });
  if (choices.wifi) rows.push(<SwitchRow key="wifi" label={t("android.wifi.title")} checked={settings.wifi} onChange={(wifi) => change({ wifi })} />);

  return (
    <>
      {rows.length > 0 && (
        <WindowSection title={t("phonePlan.records")} hueIndex={0}>
          <Rows>{rows}</Rows>
        </WindowSection>
      )}
      {allFolders.length > 0 && (
        <WindowSection title={t("nav.files")} hueIndex={1}>
          <ul className="flex max-h-64 flex-col gap-1 overflow-y-auto">
            {allFolders.map((f) => (
              <li key={f}>
                <Checkbox checked={folders.includes(f)} onChange={() => change({ folders: toggled(folders, f) })} label={f} />
              </li>
            ))}
          </ul>
        </WindowSection>
      )}
      <WindowSection title={t("android.apps.title")} hint={t("phonePlan.appsHint")} hueIndex={2}>
        <input
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={t("android.apps.search")}
          aria-label={t("android.apps.search")}
          className="glim-input w-full"
        />
        {apps.length === 0 ? (
          <p className="text-sm text-stone-textMuted">{t("android.apps.empty")}</p>
        ) : (
          <>
            <Checkbox checked={allIn} onChange={takeShown} label={t("android.apps.selectAll")} />
            <ul className="flex flex-col gap-1">
              {apps.map((a) => (
                <li key={a.package}>
                  <Checkbox checked={!excluded.includes(a.package)} onChange={() => change({ excluded: toggled(excluded, a.package) })} label={a.label} />
                </li>
              ))}
            </ul>
          </>
        )}
      </WindowSection>
    </>
  );
}
