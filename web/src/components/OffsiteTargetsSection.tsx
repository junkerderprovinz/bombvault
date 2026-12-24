import { useEffect, useState, type ReactNode } from "react";
import { EmptyState } from "@glimstone/react/EmptyState";
import type { OffsiteTarget } from "../lib/api";
import {
  listOffsiteTargets,
  createOffsiteTarget,
  updateOffsiteTarget,
  deleteOffsiteTarget,
  excludeFromTarget,
  testOffsiteTarget,
  destinationForDomain,
  type Destination,
} from "../lib/api";
import type { NewTargetExclusion } from "../lib/api";
import { credSetLabel, useCloudCredSets } from "../lib/useCloudCredSets";
import { offsiteTargetLabel, offsiteTargetsChanged, subscribeOffsiteTargets, type OffsiteDomain } from "../lib/useOffsiteTargets";
import { useT } from "../lib/i18n";
import { sizeUnit } from "../lib/numberFormat";
import { STORAGE_CLASSES } from "../lib/storageClasses";
import { SelectField } from "./SelectField";
import { Toggle } from "./Toggle";
import { UnitInput } from "./glim-local/UnitField";
import { Rows, SettingRow } from "./storage/rows";
import { InfoBubble } from "./InfoBubble";
import { CompressionSelector } from "./CompressionSelector";
import { Badge, type BadgeSize } from "./Badge";
import { CardFoot } from "../pages/settings/shared";
import { Button } from "./Button";
import { ConfirmButton } from "./ConfirmButton";
import { IconAdd } from "./Sidebar";
import { withLtrFragments, REPO_LOCAL_HINT_LTR_FRAGMENTS } from "../lib/ltrFragments";
import { useToast } from "../lib/toast";
import { destinationsChanged, useDestinations } from "../lib/useDestinations";
import { useNamedRepos } from "../lib/useNamedRepos";
import { isPlacementDomain, offQualifier } from "../lib/placement";
import { placementErrorText, pushSaveWarnings } from "../lib/placementCodes";
import { placementChanged } from "../lib/placementEvents";
import { alsoDirectText, directUse, retentionLowered, type DirectUse } from "../lib/directRepo";
import { useNewTargetQuestion } from "./placement/NewTargetQuestion";
import { offsiteVerdict } from "../lib/offsiteVerdict";
import { useTestVerdict } from "../lib/useTestVerdict";
import { TestButton, VerdictLine } from "./TestButton";
import { EmptyArt } from "./emptyArt";

// The storage-class and immutable tags on a target row. Medium is the app's
// usual chip size.
const ROW_BADGE_SIZE: BadgeSize = "medium";

// Editor for a domain's additional off-site targets (sortOrder > 0). The
// primary target (sortOrder 0, synced from the Settings off-site config) has
// its own editor above. This section owns no Settings state: it calls the
// off-site-targets API directly and re-reads its list. Every target of a
// domain replicates on that domain's schedule.
//
// Unlike the rest of Settings, the editor keeps an explicit Save button. A new
// target is created through the API when saved, so saving while the user types
// would create a half-configured destination, and Cancel has to be able to
// throw a draft away.

type Domain = OffsiteDomain;
type T = ReturnType<typeof useT>["t"];
type SaveState = "idle" | "saving";

// A save that lowers retention or turns off append-only prunes the direct
// repository's own backups the same way it would the target's, so Save asks
// first and says what the direct repository loses.
function directRisk(t: T, use: DirectUse, after: OffsiteTarget): { question: string; warning: string } | null {
  const keepsLess = retentionLowered(use.target, after);
  const dropsAppendOnly = use.target.immutable && !after.immutable;
  if (!keepsLess && !dropsAppendOnly) return null;
  const warning = dropsAppendOnly ? (keepsLess ? "offsite.directBothWarn" : "offsite.directAppendOnlyOffWarn") : "offsite.directKeepLessWarn";
  return {
    question: t(dropsAppendOnly ? "offsite.directAppendOnlyOffAsk" : "offsite.directKeepLessAsk"),
    warning: t(warning).replace("{target}", () => offsiteTargetLabel(use.target)),
  };
}

// A blank draft for a new additional target. sortOrder is assigned at save time so
// it never shadows the primary (sortOrder 0).
function emptyDraft(domain: Domain): OffsiteTarget {
  return {
    id: "",
    domain,
    name: "",
    repo: "",
    credsRef: "",
    storageClass: "",
    connections: 0,
    immutable: false,
    schedule: "",
    retentionKeepLast: 0,
    retentionKeepDaily: 0,
    retentionKeepWeekly: 0,
    retentionKeepMonthly: 0,
    retentionKeepYearly: 0,
    compression: "auto",
    limitUpload: 0,
    limitDownload: 0,
    growthBudgetGb: 0,
    enabled: true,
    createdAt: 0,
    sortOrder: 0,
  };
}

// TargetRow shows one additional target with its own connection test, which
// probes this target alone; the primary editor's Test connection probes only
// the primary. `children` are the row's other actions.
function TargetRow({
  tgt,
  from,
  t,
  hueIndex,
  children,
}: {
  tgt: OffsiteTarget;
  /** The destination the target was made from. */
  from: string | null;
  t: T;
  hueIndex?: number;
  children: ReactNode;
}) {
  const test = useTestVerdict([tgt.repo, tgt.credsRef, tgt.storageClass], t("offsite.testFailed"));
  return (
    <div className="flex items-start justify-between gap-3 py-3 first:pt-0 last:pb-0 max-md:flex-col">
      <div className="flex min-w-0 flex-col gap-1">
        <span className="text-sm text-stone-text truncate max-md:whitespace-normal max-md:wrap-anywhere">{tgt.name || tgt.repo}</span>
        <span dir="ltr" className="text-xs text-stone-textMuted font-mono break-all text-start">{tgt.repo}</span>
        {from !== null && (
          <span className="text-xs text-stone-textMuted">{t("offsite.targets.fromDestination").replace("{name}", () => from)}</span>
        )}
        {/* A long repo can squeeze this column until the chip labels wrap
            to several lines; without `wrap` the tinted background would
            stay one line tall. */}
        <span className="flex flex-wrap gap-2">
          <Badge tone="neutral" size={ROW_BADGE_SIZE} wrap>
            {tgt.storageClass || t("cloud.storageClass.default")}
          </Badge>
          {!tgt.enabled && (
            <Badge tone="muted" size={ROW_BADGE_SIZE} wrap>
              {offQualifier(t)}
            </Badge>
          )}
          {tgt.immutable && (
            <Badge tone="ok" size={ROW_BADGE_SIZE} wrap>
              {t("offsite.immutable")}
            </Badge>
          )}
        </span>
        <VerdictLine verdict={test.verdict} />
      </div>
      {/* On a phone the actions move under the name, which otherwise
          shrinks to a column one character wide beside them. */}
      <div className="flex shrink-0 flex-wrap items-start gap-2">
        <TestButton
          label={t("offsite.targets.test")}
          labelKey="offsite.targets.test"
          test={test}
          hueIndex={hueIndex}
          onClick={() => void test.run(async () => offsiteVerdict(await testOffsiteTarget(tgt.id), t))}
        />
        {children}
      </div>
    </div>
  );
}

export function OffsiteTargetsSection({
  domain,
  t,
  hueIndex,
}: {
  domain: Domain;
  t: T;
  /** The enclosing Card's hue. Every button in the section takes it,
   *  including a row's Test/Edit/Remove, which stay tone="neutral" but still
   *  pick up its focus ring. */
  hueIndex?: number;
}) {
  const { push } = useToast();
  const [targets, setTargets] = useState<OffsiteTarget[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [loadErr, setLoadErr] = useState<string | null>(null);
  // The target being edited: null = editor closed; id "" = a new target.
  const [draft, setDraft] = useState<OffsiteTarget | null>(null);
  const [saveState, setSaveState] = useState<SaveState>("idle");
  const [confirmRemove, setConfirmRemove] = useState<string | null>(null);
  const [removingId, setRemovingId] = useState<string | null>(null);
  // One shake nonce per action is enough: only one editor and one remove
  // confirmation can be open at a time.
  const [saveShake, setSaveShake] = useState(0);
  const [removeShake, setRemoveShake] = useState(0);
  // The shared hook rather than a local copy, because the Sign-ins card on the
  // same page can add a set while this section is mounted.
  const credSets = useCloudCredSets();
  const repos = useNamedRepos();
  const { destinations } = useDestinations();
  const { ask, dialog: newTargetDialog } = useNewTargetQuestion();
  const { lang } = useT();
  const saved = draft ? targets.find((x) => x.id === draft.id) : undefined;
  const savedUse = saved ? directUse(saved, repos) : undefined;
  const risk = draft && savedUse ? directRisk(t, savedUse, draft) : null;

  function refresh() {
    listOffsiteTargets(domain)
      .then((r) => {
        if (r.ok) {
          // Additional targets only: the primary (sortOrder 0, synced from the
          // Settings off-site config) is owned by the single editor above.
          setTargets((r.targets ?? []).filter((x) => x.sortOrder > 0));
          setLoaded(true);
          setLoadErr(null);
        } else {
          setLoadErr(r.error ?? t("offsite.targets.loadError"));
        }
      })
      .catch(() => setLoadErr(t("offsite.targets.loadError")));
  }
  // domain is fixed for a mounted instance. The shared broadcast brings in
  // writes from any section, including a target minted by accepting a fleet
  // mesh offer.
  useEffect(() => {
    refresh();
    return subscribeOffsiteTargets(refresh);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [domain]);

  function openNew() {
    setDraft(emptyDraft(domain));
    setSaveState("idle");
  }

  // A domain without a placement row has no destination buttons there, so
  // its destinations are offered here.
  const unusedDestinations = isPlacementDomain(domain) ? [] : destinations.filter((d) => !d.domains.includes(domain));

  async function addFrom(d: Destination) {
    const r = await destinationForDomain(d.id, domain).catch((e: unknown) => ({ ok: false, error: e instanceof Error ? e.message : undefined }));
    if (!r.ok) {
      push(placementErrorText(t, lang, r, "settings.error"), "fail");
      return;
    }
    push(t("offsite.targets.addedFrom").replace("{name}", () => d.name), "success");
    offsiteTargetsChanged();
    destinationsChanged();
  }

  // Name, location, credentials, storage class and append-only of a target
  // made from a destination belong to the destination.
  function destinationOf(tgt: OffsiteTarget): string | null {
    if (!tgt.destinationId) return null;
    return destinations.find((d) => d.id === tgt.destinationId)?.name ?? tgt.name;
  }

  function openEdit(tgt: OffsiteTarget) {
    setDraft({ ...tgt });
    setSaveState("idle");
  }

  function closeEditor() {
    setDraft(null);
    setSaveState("idle");
  }

  // Save stays enabled while the repo is blank, so the check below is
  // reachable.
  async function saveDraft() {
    if (!draft) return;
    if (draft.repo.trim() === "") {
      push(t("offsite.targets.repoRequired"), "fail");
      setSaveShake((n) => n + 1);
      return;
    }
    const location = draft.repo.trim();
    let alsoExclude: NewTargetExclusion | undefined;
    // The question does a round trip of its own before its dialog appears, and
    // a disabled Save is all that keeps a second click from writing a second
    // target.
    setSaveState("saving");
    if (!saved || saved.repo.trim() !== location) {
      const answer = await ask({
        domain,
        location,
        targetId: saved?.id,
        name: draft.name.trim() || location,
        moved: saved !== undefined,
        as: "target",
      });
      if (!answer.go) {
        setSaveState("idle");
        if (answer.refused) setSaveShake((n) => n + 1);
        return;
      }
      alsoExclude = answer.alsoExclude ?? undefined;
    }
    let exclusionsWritten = true;
    try {
      if (draft.id === "") {
        // A sortOrder above every existing target, so a later Settings save
        // cannot mistake the new one for the primary and overwrite it.
        const maxSort = targets.reduce((m, x) => Math.max(m, x.sortOrder), 0);
        const r = await createOffsiteTarget(
          {
            domain: draft.domain,
            name: draft.name.trim(),
            repo: location,
            credsRef: draft.credsRef,
            storageClass: draft.storageClass,
            connections: draft.connections,
            immutable: draft.immutable,
            schedule: draft.schedule,
            retentionKeepLast: draft.retentionKeepLast,
            retentionKeepDaily: draft.retentionKeepDaily,
            retentionKeepWeekly: draft.retentionKeepWeekly,
            retentionKeepMonthly: draft.retentionKeepMonthly,
            retentionKeepYearly: draft.retentionKeepYearly,
            compression: draft.compression,
            limitUpload: draft.limitUpload,
            limitDownload: draft.limitDownload,
            growthBudgetGb: draft.growthBudgetGb,
            enabled: draft.enabled,
            sortOrder: maxSort + 1,
          },
          alsoExclude
        );
        if (!r.ok) throw new Error(placementErrorText(t, lang, r, "settings.error"));
      } else {
        const r = await updateOffsiteTarget(
          draft.id,
          {
            ...draft,
            name: draft.name.trim(),
            repo: location,
          },
          alsoExclude
        );
        if (!r.ok) {
          // The target itself is stored behind this code, so the save counts as
          // done and only what it should leave out still has to be written.
          if (r.code !== "exclusion-unsaved" || !alsoExclude || !isPlacementDomain(domain)) {
            throw new Error(placementErrorText(t, lang, r, "settings.error"));
          }
          const ex = await excludeFromTarget({ domain, targetId: draft.id, ...alsoExclude });
          if (!ex.ok) {
            exclusionsWritten = false;
            push(placementErrorText(t, lang, ex, "settings.error"), "fail");
          }
        }
        pushSaveWarnings(push, t, r.warnings);
      }
      // The target is stored and its exclusions are not, so the line names that
      // instead of reporting a save that went through whole.
      if (exclusionsWritten) push(t("settings.saved"), "success");
      else push(t("placementCode.exclusionUnsaved"), "warn");
      closeEditor();
      offsiteTargetsChanged();
      if (alsoExclude) placementChanged();
    } catch (e) {
      setSaveState("idle");
      push(e instanceof Error ? e.message : t("settings.error"), "fail");
      setSaveShake((n) => n + 1);
    }
  }

  // deleteOffsiteTarget resolves {ok: false} instead of throwing when the
  // server refuses, for example for an append-only target.
  async function remove(id: string) {
    setRemovingId(id);
    try {
      const r = await deleteOffsiteTarget(id);
      if (!r.ok) {
        push(placementErrorText(t, lang, r, "settings.error"), "fail");
        setRemoveShake((n) => n + 1);
        return;
      }
      setConfirmRemove(null);
      offsiteTargetsChanged();
    } catch (e) {
      push(e instanceof Error ? e.message : t("settings.error"), "fail");
      setRemoveShake((n) => n + 1);
    } finally {
      setRemovingId(null);
    }
  }

  const inputCls =
    "rounded-control bg-stone-surface3 text-stone-text text-sm font-mono px-3 py-1.5 glim-field-focus-well";
  const draftFrom = draft ? destinationOf(draft) : null;
  const numCls =
    "rounded-control bg-stone-surface3 text-stone-text text-sm px-3 py-1.5 w-full glim-field-focus-well";

  return (
    <div className="flex flex-col gap-3">
      {newTargetDialog}
      <div className="flex flex-col gap-0.5">
        <span className="flex items-center gap-1.5 text-xs font-semibold text-stone-textSub uppercase tracking-widest">
          {t("offsite.targets.title")}
          <InfoBubble tip={`${t("offsite.targets.hint")} ${t("offsite.targets.scheduleNote")}`} />
        </span>
      </div>

      {loadErr && <span className="text-xs text-statusFail wrap-break-word">{loadErr}</span>}

      {loaded && targets.length === 0 && !draft && (
        <EmptyState nested glyph={<EmptyArt name="shelf" />} title={t("offsite.targets.none")} />
      )}

      {targets.length > 0 && (
        <Rows>
          {targets.map((tgt) => (
            <TargetRow key={tgt.id} tgt={tgt} from={destinationOf(tgt)} t={t} hueIndex={hueIndex}>
              <Button
                label={t("offsite.targets.edit")}
                labelKey="offsite.targets.edit"
                tone="neutral"
                hueIndex={hueIndex}
                onClick={() => openEdit(tgt)}
              />
              {/* Neutral like Edit, not red. The two-click confirm, whose label
                  changes, is what guards the removal. */}
              {confirmRemove === tgt.id ? (
                <Button
                  key={removeShake}
                  label={t("offsite.targets.confirmRemove")}
                  labelKey="offsite.targets.confirmRemove"
                  tone="neutral"
                  hueIndex={hueIndex}
                  onClick={() => void remove(tgt.id)}
                  disabled={removingId === tgt.id}
                  busy={removingId === tgt.id}
                  title={removingId === tgt.id ? t("offsite.targets.removing") : undefined}
                  className={removeShake ? "glim-shake" : ""}
                />
              ) : (
                <Button
                  label={t("offsite.targets.remove")}
                  labelKey="offsite.targets.remove"
                  tone="neutral"
                  hueIndex={hueIndex}
                  onClick={() => setConfirmRemove(tgt.id)}
                />
              )}
            </TargetRow>
          ))}
        </Rows>
      )}

      {/* Editor form (new or edit) */}
      {draft && (
        <div className="glim-tile flex flex-col gap-3 rounded-card p-3">
          {savedUse && <p className="text-xs text-stone-textMuted">{alsoDirectText(t, savedUse)}</p>}
          {draftFrom !== null && (
            <p className="text-xs text-stone-textMuted">{t("offsite.targets.fromDestinationEdit").replace("{name}", () => draftFrom)}</p>
          )}
          <Rows>
            <SettingRow label={t("offsite.targets.name")} htmlFor="offsite-target-name">
              <input
                id="offsite-target-name"
                value={draft.name}
                onChange={(e) => setDraft((d) => (d ? { ...d, name: e.target.value } : d))}
                disabled={draftFrom !== null}
                spellCheck={false}
                placeholder={t("offsite.targets.namePlaceholder")}
                className={`w-72 max-w-full ${inputCls}`}
              />
            </SettingRow>
            <SettingRow label={t("offsite.wizard.repoUrl")} htmlFor="offsite-target-repo">
              <input
                id="offsite-target-repo"
                value={draft.repo}
                onChange={(e) => setDraft((d) => (d ? { ...d, repo: e.target.value } : d))}
                disabled={draftFrom !== null}
                spellCheck={false}
                placeholder={t("offsite.wizard.repoUrlPlaceholder")}
                dir="ltr"
                className={`w-72 max-w-full ${inputCls} text-start`}
              />
            </SettingRow>
          </Rows>
          <span className="-mt-1 text-xs text-stone-textMuted">
            {withLtrFragments(t("offsite.repoLocalHint"), REPO_LOCAL_HINT_LTR_FRAGMENTS)}
          </span>
          <Rows>
            <SettingRow label={t("offsite.targets.credsLabel")} htmlFor="offsite-target-creds">
              <SelectField
                id="offsite-target-creds"
                value={draft.credsRef}
                onChange={(v) => setDraft((d) => (d ? { ...d, credsRef: v } : d))}
                disabled={draftFrom !== null}
                label={t("offsite.targets.credsLabel")}
                options={[
                  { value: "", label: t("offsite.targets.credsDefault") },
                  ...credSets.map((c) => ({ value: c.id, label: credSetLabel(t, c) })),
                ]}
                className={inputCls}
              />
            </SettingRow>
            <SettingRow label={t("cloud.storageClass.label")} htmlFor="offsite-target-class">
              <SelectField
                id="offsite-target-class"
                value={draft.storageClass}
                onChange={(v) => setDraft((d) => (d ? { ...d, storageClass: v } : d))}
                disabled={draftFrom !== null}
                label={t("cloud.storageClass.label")}
                options={[
                  { value: "", label: t("cloud.storageClass.default") },
                  ...STORAGE_CLASSES.map((sc) => ({ value: sc, label: sc })),
                ]}
                className={inputCls}
              />
            </SettingRow>
          </Rows>

          <CompressionSelector
            value={draft.compression}
            onChange={(c) => setDraft((d) => (d ? { ...d, compression: c } : d))}
          />

          {/* Append-only (immutable) toggle */}
          <div className="flex items-start justify-between gap-4">
            <div className="flex flex-col gap-0.5">
              <span className="text-sm text-stone-text">{t("offsite.immutable")}</span>
              <span className="text-xs text-stone-textMuted">{t("offsite.immutableHint")}</span>
            </div>
            <Toggle
              hideLabel
              label={t("offsite.immutable")}
              checked={draft.immutable}
              onChange={(v) => setDraft((d) => (d ? { ...d, immutable: v } : d))}
              disabled={draftFrom !== null}
              className="mt-0.5"
            />
          </div>

          {/* Retention */}
          <div className="flex flex-col gap-2">
            <span className="text-xs text-stone-textSub">{t("offsite.targets.retentionTitle")}</span>
            <Rows>
              {([
                ["retentionKeepLast", "settings.retentionLast", "settings.retentionLastInfo", undefined],
                ["retentionKeepDaily", "settings.retentionDaily", "settings.retentionDailyInfo", "unitFields.unitDays"],
                ["retentionKeepWeekly", "settings.retentionWeekly", "settings.retentionWeeklyInfo", "unitFields.unitWeeks"],
                ["retentionKeepMonthly", "settings.retentionMonthly", "settings.retentionMonthlyInfo", "unitFields.unitMonths"],
                ["retentionKeepYearly", "settings.retentionYearly", "settings.retentionYearlyInfo", "unitFields.unitYears"],
              ] as const).map(([key, label, info, unit]) => (
                <SettingRow key={key} label={t(label)} hint={t(info)} htmlFor={`offsite-target-${key}`}>
                  <UnitInput
                    id={`offsite-target-${key}`}
                    unit={unit && t(unit)}
                    min={0}
                    value={draft[key]}
                    onChange={(e) => {
                      const n = Math.max(0, parseInt(e.target.value, 10) || 0);
                      setDraft((d) => (d ? { ...d, [key]: n } : d));
                    }}
                    className={numCls}
                  />
                </SettingRow>
              ))}
            </Rows>
          </div>

          {/* Growth budget */}
          <SettingRow label={t("offsite.retention.budget")} note={t("offsite.retention.budgetNote")} htmlFor="offsite-target-budget">
            <UnitInput
              id="offsite-target-budget"
              unit={sizeUnit("gigabyte")}
              min={0}
              value={draft.growthBudgetGb}
              onChange={(e) => {
                const n = Math.max(0, parseInt(e.target.value, 10) || 0);
                setDraft((d) => (d ? { ...d, growthBudgetGb: n } : d));
              }}
              className={numCls}
            />
          </SettingRow>

          <div className="flex items-center gap-3 flex-wrap">
            <Button
              label={t("offsite.targets.cancel")}
              labelKey="offsite.targets.cancel"
              tone="neutral"
              onClick={closeEditor}
            />
            {risk ? (
              <ConfirmButton
                key={saveShake}
                label={t("offsite.targets.save")}
                labelKey="offsite.targets.save"
                tone="accent"
                question={risk.question}
                warning={risk.warning}
                onConfirm={() => void saveDraft()}
                disabled={saveState === "saving"}
                busy={saveState === "saving"}
                className={saveShake ? "glim-shake" : ""}
              />
            ) : (
              <Button
                key={saveShake}
                label={t("offsite.targets.save")}
                labelKey="offsite.targets.save"
                tone="accent"
                onClick={() => void saveDraft()}
                disabled={saveState === "saving"}
                busy={saveState === "saving"}
                title={saveState === "saving" ? t("common.saving") : undefined}
                className={saveShake ? "glim-shake" : ""}
              />
            )}
          </div>
        </div>
      )}

      {!draft && unusedDestinations.length > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          {unusedDestinations.map((d) => (
            <Button
              key={d.id}
              label={t("offsite.targets.addFrom").replace("{name}", () => d.name)}
              labelKey="offsite.targets.addFrom"
              glyph={<IconAdd />}
              tone="neutral"
              onClick={() => void addFrom(d)}
              className="glim-btn-wrap"
            />
          ))}
          <InfoBubble tip={t("offsite.targets.addFromTip")} />
        </div>
      )}
      {!draft && (
        <CardFoot>
          <Button
            label={t("offsite.targets.add")}
            labelKey="offsite.targets.add"
            glyph={<IconAdd />}
            tone="accent"
            onClick={openNew}
            hueIndex={hueIndex}
            className="glim-btn-wrap"
          />
        </CardFoot>
      )}
    </div>
  );
}
