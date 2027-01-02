import { useEffect, useState } from "react";
import { watchButtonRowFit } from "@glimstone/core";
import { Card } from "@glimstone/react/Card";
import { Button } from "../../components/Button";
import { Checkbox } from "../../components/Checkbox";
import { CadenceBuilder } from "../../components/CadenceBuilder";
import { UnitInput } from "../../components/glim-local/UnitField";
import { NumberField } from "../../components/NumberField";
import { RepoPicker } from "../../components/RepoPicker";
import { Toggle } from "../../components/Toggle";
import { IconCheck } from "../../components/navGlyphs";
import { getAndroidApps, getAndroidLabels, previewAndroidTemplate, type AndroidApp, type AppTemplate } from "../../lib/api";
import { orderedParts, toggled } from "../../lib/androidApps";
import { useT } from "../../lib/i18n";
import { PartPicker } from "./PartPicker";

const FIELD = "rounded-control bg-stone-surface2 px-3 py-1.5 text-sm text-stone-text glim-field-focus";

interface Props {
  template: AppTemplate;
  onSave: (t: AppTemplate) => Promise<boolean>;
  onCancel: () => void;
}

/** TemplateEditor changes one template: which apps, which parts, where to
 *  and when. */
export function TemplateEditor({ template, onSave, onCancel }: Props) {
  const { t } = useT();
  const [draft, setDraft] = useState<AppTemplate>(template);
  const [apps, setApps] = useState<AndroidApp[]>([]);
  const [labels, setLabels] = useState<string[]>([]);
  const [matching, setMatching] = useState<{ package: string; label: string }[] | null>(null);
  const [busy, setBusy] = useState(false);
  const picked = draft.select.packages ?? [];
  const tags = draft.select.tags ?? [];

  useEffect(() => {
    getAndroidApps()
      .then((r) => setApps(r.ok ? (r.apps ?? []) : []))
      .catch(() => setApps([]));
    getAndroidLabels()
      .then((r) => setLabels(r.ok ? (r.labels ?? []) : []))
      .catch(() => setLabels([]));
  }, []);

  const ruleKey = JSON.stringify(draft.select);
  useEffect(() => {
    let alive = true;
    const timer = setTimeout(() => {
      previewAndroidTemplate(JSON.parse(ruleKey))
        .then((r) => alive && setMatching(r.ok ? (r.apps ?? []) : null))
        .catch(() => alive && setMatching(null));
    }, 250);
    return () => {
      alive = false;
      clearTimeout(timer);
    };
  }, [ruleKey]);

  const conditions = draft.conditions ?? {};
  const condition = (patch: NonNullable<AppTemplate["conditions"]>) => setDraft({ ...draft, conditions: { ...conditions, ...patch } });

  const select = (patch: Partial<AppTemplate["select"]>) => setDraft({ ...draft, select: { ...draft.select, ...patch } });

  async function save() {
    setBusy(true);
    await onSave({ ...draft, name: draft.name.trim(), parts: orderedParts(draft.parts) });
    setBusy(false);
  }

  return (
    <>
      <Card title={t("android.templates.name")} hueIndex={2}>
        <input
          value={draft.name}
          onChange={(e) => setDraft({ ...draft, name: e.target.value })}
          aria-label={t("android.templates.name")}
          className="glim-input w-full"
        />
      </Card>
      <Card title={t("android.templates.rules")} hint={t("android.templates.rulesHint")} hueIndex={3}>
        <div className="flex flex-col gap-3">
          <Toggle checked={draft.select.user ?? false} onChange={(user) => select({ user })} label={t("android.templates.ruleUser")} />
          <Toggle checked={draft.select.system ?? false} onChange={(system) => select({ system })} label={t("android.templates.ruleSystem")} />
          <input
            value={draft.select.nameContains ?? ""}
            onChange={(e) => select({ nameContains: e.target.value })}
            placeholder={t("android.templates.ruleLabel")}
            aria-label={t("android.templates.ruleLabel")}
            className="glim-input w-full"
          />
          <p className="text-sm text-stone-textMuted">{labels.length > 0 ? t("android.templates.ruleTags") : t("android.templates.noLabels")}</p>
          <ul className="flex flex-col gap-1">
            {labels.map((l) => (
              <li key={l}>
                <Checkbox checked={tags.includes(l)} onChange={() => select({ tags: toggled(tags, l) })} label={l} />
              </li>
            ))}
          </ul>
          <label className="flex items-center gap-3 text-sm text-stone-text">
            <span>{t("android.templates.ruleDays")}</span>
            <UnitInput
              unit={t("unitFields.unitDays")}
              aria-label={t("android.templates.ruleDays")}
              min={1}
              max={3650}
              value={draft.select.updatedWithinDays ?? ""}
              onChange={(e) => select({ updatedWithinDays: Math.min(3650, Math.max(0, Number(e.target.value) || 0)) || undefined })}
              className={FIELD}
            />
          </label>
          <p className="text-sm text-stone-textMuted">{t("android.templates.rulePicked")}</p>
          <ul className="flex max-h-64 flex-col gap-1 overflow-y-auto">
            {apps.map((a) => (
              <li key={a.package}>
                <Checkbox checked={picked.includes(a.package)} onChange={() => select({ packages: toggled(picked, a.package) })} label={a.label} />
              </li>
            ))}
          </ul>
        </div>
      </Card>
      <Card title={t("android.templates.previewTitle")} hueIndex={3}>
        {matching !== null && matching.length === 0 ? (
          <p className="text-sm text-stone-textMuted">{t("android.templates.previewNone")}</p>
        ) : (
          <ul className="flex max-h-48 flex-col gap-1 overflow-y-auto text-sm text-stone-text">
            {(matching ?? []).map((a) => (
              <li key={a.package}>{a.label}</li>
            ))}
          </ul>
        )}
      </Card>
      <Card title={t("android.parts")} hueIndex={4}>
        <PartPicker value={draft.parts} onChange={(parts) => setDraft({ ...draft, parts })} />
      </Card>
      <Card title={t("android.templates.where")} hueIndex={5}>
        <RepoPicker
          value={draft.repo ?? ""}
          onChange={(repo) => setDraft({ ...draft, repo })}
          emptyLabel={t("android.templates.repoEmpty")}
          hint={t("android.templates.repoHint")}
        />
      </Card>
      <Card title={t("android.templates.when")} hueIndex={6}>
        <div className="flex flex-col gap-4">
          <CadenceBuilder label={t("android.templates.when")} value={draft.cadence || "off"} onChange={(cadence) => setDraft({ ...draft, cadence })} hueIndex={6} />
          <label className="flex items-center gap-3 text-sm text-stone-text">
            <span>{t("android.templates.keep")}</span>
            <NumberField
              min={1}
              max={365}
              value={draft.keep ?? 3}
              onChange={(e) => setDraft({ ...draft, keep: Math.min(365, Math.max(1, Number(e.target.value) || 1)) })}
              wrapperClassName="w-28"
              className={`${FIELD} w-full`}
            />
          </label>
        </div>
      </Card>
      <Card title={t("android.cond.title")} hint={t("android.cond.hint")} hueIndex={7}>
        <div className="flex flex-col gap-3">
          <Toggle checked={conditions.charging ?? false} onChange={(charging) => condition({ charging })} label={t("android.cond.charging")} />
          <Toggle checked={conditions.unmeteredWifi ?? false} onChange={(unmeteredWifi) => condition({ unmeteredWifi })} label={t("android.cond.wifi")} />
          <Toggle checked={conditions.idle ?? false} onChange={(idle) => condition({ idle })} label={t("android.cond.idle")} />
          <label className="flex items-center gap-3 text-sm text-stone-text">
            <span>{t("android.cond.battery")}</span>
            <UnitInput
              unit="%"
              aria-label={t("android.cond.battery")}
              min={0}
              max={100}
              value={conditions.minBattery ?? ""}
              onChange={(e) => condition({ minBattery: Math.min(100, Math.max(0, Number(e.target.value) || 0)) || undefined })}
              className={FIELD}
            />
          </label>
        </div>
      </Card>
      <div ref={watchButtonRowFit} className="glim-empty-foot items-center gap-2">
        <Button label={t("android.templates.cancel")} labelKey="android.templates.cancel" tone="neutral" onClick={onCancel} />
        <Button label={t("android.templates.save")} labelKey="android.templates.save" glyph={<IconCheck />} busy={busy} disabled={busy || draft.name.trim() === "" || draft.parts.length === 0} onClick={() => void save()} />
      </div>
    </>
  );
}
