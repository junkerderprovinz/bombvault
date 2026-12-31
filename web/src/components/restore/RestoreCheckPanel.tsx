// RestoreCheckPanel shows the pre-flight checklist of a restore and its plan:
// what the restore adds, replaces and leaves, how the definition it recreates
// differs from the one in use, and which other containers share its folders.
// The caller owns the check (useRestoreCheck) and gates its Start button on it.

import { useState } from "react";
import type { CheckLine, DefinitionChange, PlanChange, PlanZvol, RestorePlan } from "../../lib/api";
import type { TranslationKey, useT } from "../../lib/i18n";
import { humanBytes } from "../../lib/forecast";
import { CHECK_LINE_LABEL, type RestoreCheck } from "../../lib/useRestoreCheck";
import { Button } from "../Button";
import { InfoBubble } from "../InfoBubble";
import { IconCheck, IconClose } from "../navGlyphs";
import { IconSync } from "../Sidebar";
import { Rows, SettingRow } from "../storage/rows";
import { InstanceWindow } from "../../pages/instances/InstanceWindow";

type T = ReturnType<typeof useT>["t"];

const STATUS_INK: Record<CheckLine["status"], string> = {
  ok: "text-statusOk",
  fail: "text-statusFail",
  skip: "text-stone-textMuted",
};
const STATUS_LABEL: Record<CheckLine["status"], TranslationKey> = {
  ok: "restoreCheck.status.ok",
  fail: "restoreCheck.status.fail",
  skip: "restoreCheck.status.skip",
};

const REASON: Record<string, TranslationKey> = {
  unencrypted: "restoreCheck.reason.unencrypted",
  "no-repository": "restoreCheck.reason.noRepository",
  "no-snapshot": "restoreCheck.reason.noSnapshot",
  "no-definition": "restoreCheck.reason.noDefinition",
  download: "restoreCheck.reason.download",
  "nothing-written": "restoreCheck.reason.nothing",
  unmeasured: "restoreCheck.reason.unmeasured",
};

const CHANGE_LABEL: Record<PlanChange, TranslationKey> = {
  added: "restoreCheck.change.added",
  changed: "restoreCheck.change.changed",
  removed: "restoreCheck.change.removed",
  extra: "restoreCheck.change.extra",
};

const DEF_CHANGE_LABEL: Record<PlanChange, TranslationKey> = {
  added: "restoreCheck.def.added",
  changed: "restoreCheck.def.changed",
  removed: "restoreCheck.def.removed",
  extra: "restoreCheck.def.removed",
};

const FIELD_LABEL: Record<DefinitionChange["field"], TranslationKey> = {
  image: "restoreCheck.field.image",
  port: "restoreCheck.field.port",
  env: "restoreCheck.field.env",
  volume: "restoreCheck.field.volume",
  memory: "restoreCheck.field.memory",
  vcpus: "restoreCheck.field.vcpus",
  disk: "restoreCheck.field.disk",
  network: "restoreCheck.field.network",
};

/** checkLineText says what a line of the checklist found, or "" when it has nothing to add. */
export function checkLineText(c: CheckLine, t: T): string {
  if (c.id === "space" && (c.status === "ok" || c.reason === "short") && c.free !== undefined) {
    return t("restoreCheck.space")
      .replace("{need}", humanBytes(c.need ?? 0))
      .replace("{free}", humanBytes(c.free ?? 0));
  }
  if (c.reason === "parent-missing") return t("restoreCheck.reason.parentMissing").replace("{name}", c.detail ?? "");
  if (c.reason === "pool-missing") return t("restoreCheck.reason.poolMissing").replace("{name}", c.detail ?? "");
  if (c.reason === "network-missing") return t("restoreCheck.reason.networkMissing").replace("{name}", c.detail ?? "");
  if (c.reason === "network-gone") return t("restoreCheck.reason.networkGone").replace("{name}", c.detail ?? "");
  if (c.reason === "shared-network-gone")
    return t("restoreCheck.reason.sharedNetworkGone").replaceAll("{name}", c.detail ?? "");
  if (c.reason === "program-open")
    return t("restoreCheck.reason.programOpen").replace("{name}", c.detail ?? "").replace("{again}", t("restoreCheck.recheck"));
  if (c.reason === "program-unseen") return t("restoreCheck.reason.programUnseen").replaceAll("{name}", c.detail ?? "");
  if (c.reason === "network-unreadable")
    return t("restoreCheck.reason.networkUnreadable").replace("{error}", c.detail ?? "");
  if (c.detail)
    return c.id === "snapshot" && c.status === "ok" ? t("restoreCheck.snapshotId").replace("{id}", c.detail) : c.detail;
  return c.reason && REASON[c.reason] ? t(REASON[c.reason]) : "";
}

/** check.recheck is left out where the result is a finished answer, as in a
 *  confirm dialog. */
export function RestoreCheckPanel({
  check,
  t,
}: {
  check: Pick<RestoreCheck, "state"> & { recheck?: () => void };
  t: T;
}) {
  const { state } = check;
  if (state.phase === "idle") return null;
  const lines = state.phase === "done" ? (state.result.checks ?? []) : [];
  const plan = state.phase === "done" ? state.result.plan : null;
  const members = state.phase === "done" ? (state.result.members ?? []) : [];

  return (
    <section className="flex flex-col gap-2" aria-live="polite" aria-busy={state.phase === "running"}>
      <div className="flex flex-wrap items-center gap-2">
        <h4 className="text-sm font-semibold text-stone-textSub">{t("restoreCheck.title")}</h4>
        <InfoBubble tip={t("restoreCheck.titleHint")} />
        {state.phase === "running" && (
          <span className="text-caption text-stone-textMuted">{t("restoreCheck.running")}</span>
        )}
        {check.recheck && (
          <Button
            label={t("restoreCheck.recheck")}
            labelKey="restoreCheck.recheck"
            glyph={<IconSync />}
            variant="icon"
            tone="subtle"
            onClick={check.recheck}
            disabled={state.phase === "running"}
            className="ms-auto"
          />
        )}
      </div>
      {state.phase === "error" && (
        <p className="text-sm text-statusFail">{t("restoreCheck.failed").replace("{error}", state.error)}</p>
      )}
      {state.phase === "running" && <PendingLines t={t} />}
      {lines.length > 0 && <CheckLines lines={lines} t={t} />}
      {plan && <PlanView plan={plan} t={t} />}
      {members.map((m) => (
        <div key={m.name} className="flex flex-col gap-2 pt-2">
          <h5 className="font-mono text-sm font-semibold text-stone-text" dir="ltr">
            {m.name}
          </h5>
          <CheckLines lines={m.checks} t={t} />
          {m.plan && <PlanView plan={m.plan} t={t} />}
        </div>
      ))}
    </section>
  );
}

/** The lines every check answers, shown while it runs so the list stands from
 *  the start. A missing network only ever comes back as a failure,
 *  and only a few folders belong to a program. */
const PENDING: CheckLine["id"][] = ["repository", "key", "snapshot", "space"];

function PendingLines({ t }: { t: T }) {
  return (
    <div data-testid="restore-check-pending">
      <Rows as="ul">
        {PENDING.map((id) => (
          <SettingRow
            key={id}
            as="li"
            label={t(CHECK_LINE_LABEL[id])}
            glyph={
              <span className="flex h-5 w-4 items-center justify-center">
                <span className="h-3 w-3 animate-spin rounded-full border-2 border-stone-textMuted border-t-transparent" />
              </span>
            }
          />
        ))}
      </Rows>
    </div>
  );
}

function CheckLines({ lines, t }: { lines: CheckLine[]; t: T }) {
  return (
    <Rows as="ul">
      {lines.map((c) => (
        <SettingRow
          key={c.id}
          as="li"
          label={t(CHECK_LINE_LABEL[c.id])}
          glyph={
            <span className={`flex h-5 w-4 items-center justify-center [&_svg]:h-3.5 [&_svg]:w-3.5 ${STATUS_INK[c.status]}`}>
              {c.status === "ok" ? <IconCheck /> : c.status === "fail" ? <IconClose /> : <span className="h-1.5 w-1.5 rounded-full bg-current" />}
            </span>
          }
          note={checkLineText(c, t) || undefined}
        >
          <span className={`text-caption font-semibold ${STATUS_INK[c.status]}`}>{t(STATUS_LABEL[c.status])}</span>
        </SettingRow>
      ))}
    </Rows>
  );
}

function PlanView({ plan, t }: { plan: RestorePlan; t: T }) {
  const [open, setOpen] = useState(false);
  const counts: [number, TranslationKey][] = [
    [plan.added, "restoreCheck.plan.added"],
    [plan.changed, "restoreCheck.plan.changed"],
    [plan.unchanged, "restoreCheck.plan.unchanged"],
  ];
  // A VM whose disks are all zvols restores no files, and four zeros above
  // the zvol list would only look like a plan that found nothing.
  const zvolsOnly = (plan.zvols?.length ?? 0) > 0 && plan.added + plan.changed + plan.unchanged + plan.extra === 0;
  return (
    <div className="flex flex-col gap-2 border-t border-stone-border/60 pt-3">
      <div className="flex flex-wrap items-center gap-2">
        <h5 className="text-sm font-semibold text-stone-text">{t("restoreCheck.plan.title")}</h5>
        <InfoBubble tip={t("restoreCheck.plan.titleHint")} />
      </div>
      {!zvolsOnly && (
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-stone-text">
          {counts.map(([n, key]) => (
            <span key={key}>{t(key, n)}</span>
          ))}
          <span className="inline-flex items-center gap-1">
            {t("restoreCheck.plan.extra", plan.extra)}
            <InfoBubble tip={t("restoreCheck.plan.extraHint")} />
          </span>
        </div>
      )}
      {plan.partial && <p className="text-caption text-statusWarn">{t("restoreCheck.plan.partial")}</p>}
      {plan.error && (
        <p className="text-caption text-statusWarn">{t("restoreCheck.plan.error").replace("{error}", plan.error)}</p>
      )}
      {plan.files.length > 0 && (
        <div className="flex flex-col gap-1">
          <Button
            label={t("restoreCheck.plan.showFiles")}
            labelKey="restoreCheck.plan.showFiles"
            tone="subtle"
            onClick={() => setOpen(true)}
            hint={plan.listCapped ? t("restoreCheck.plan.capped") : undefined}
            className="self-start"
          />
          {open && (
            <InstanceWindow
              title={t("restoreCheck.plan.title")}
              hint={plan.listCapped ? t("restoreCheck.plan.capped") : undefined}
              onClose={() => setOpen(false)}
              footer={<Button label={t("common.done")} labelKey="common.done" tone="accent" onClick={() => setOpen(false)} />}
            >
              <ul className="rounded-card bg-stone-ground p-2 text-caption">
                {plan.files.map((f) => (
                  <li key={f.change + f.path} className="flex items-baseline gap-2">
                    <span className="min-w-20 shrink-0 text-stone-textMuted">{t(CHANGE_LABEL[f.change])}</span>
                    <span className="min-w-0 break-all font-mono text-stone-text" dir="ltr">
                      {f.path}
                    </span>
                  </li>
                ))}
              </ul>
            </InstanceWindow>
          )}
        </div>
      )}
      {plan.zvols && plan.zvols.length > 0 && <ZvolList zvols={plan.zvols} t={t} />}
      {plan.dumpOnly && (
        <p className="rounded-card bg-statusWarnBg p-2 text-sm text-stone-text wrap-break-word">{t("restoreCheck.plan.dumpOnly")}</p>
      )}
      {plan.leftOut && plan.leftOut.length > 0 && (
        <div className="flex flex-col gap-1 rounded-card bg-statusWarnBg p-2 text-sm text-stone-text">
          <p className="wrap-break-word">{t("restoreCheck.plan.leftOut")}</p>
          {plan.leftOut.map((folder) => (
            <p key={folder} className="break-all font-mono" dir="ltr">
              {folder}
            </p>
          ))}
        </div>
      )}
      {plan.missing && <p className="text-sm text-stone-text">{t("restoreCheck.def.missing")}</p>}
      {plan.networks?.map((name) => (
        <p key={name} className="text-sm text-stone-text wrap-break-word">
          {t("restoreCheck.plan.network").replace("{name}", name)}
        </p>
      ))}
      {plan.definition.length > 0 && (
        <div className="flex flex-col gap-1">
          <div className="flex items-center gap-2">
            <h5 className="text-sm font-semibold text-stone-text">{t("restoreCheck.def.title")}</h5>
            <InfoBubble tip={t("restoreCheck.def.titleHint")} />
          </div>
          <ul className="flex flex-col gap-1 text-caption">
            {plan.definition.map((d, i) => (
              <li key={i} className="flex flex-wrap items-baseline gap-x-2">
                <span className="font-semibold text-stone-text">{t(FIELD_LABEL[d.field])}</span>
                {d.name && (
                  <span className="font-mono text-stone-text" dir="ltr">
                    {d.name}
                  </span>
                )}
                <span className="text-stone-textMuted">{t(DEF_CHANGE_LABEL[d.change])}</span>
                {(d.backup || d.now) && (
                  <span className="min-w-0 break-all font-mono text-stone-text" dir="ltr">
                    {d.backup && d.now
                      ? t("restoreCheck.def.values").replace("{backup}", d.backup).replace("{now}", d.now)
                      : d.backup || d.now}
                  </span>
                )}
              </li>
            ))}
          </ul>
        </div>
      )}
      {plan.shared.length > 0 && (
        <div className="flex flex-col gap-1 rounded-card bg-statusWarnBg p-2 text-sm text-stone-text">
          <div className="flex items-center gap-2">
            <span className="font-semibold text-statusWarn">{t("restoreCheck.shared.title")}</span>
            <InfoBubble tip={t("restoreCheck.shared.hint")} />
          </div>
          {plan.shared.map((s) => (
            <p key={s.path} className="wrap-break-word">
              {t("restoreCheck.shared.line").replace("{path}", s.path).replace("{names}", s.containers.join(", "))}
            </p>
          ))}
        </div>
      )}
    </div>
  );
}

/** The zvols a VM restore writes whole, which no file list shows. */
function ZvolList({ zvols, t }: { zvols: PlanZvol[]; t: T }) {
  return (
    <div className="flex flex-col gap-1">
      <div className="flex items-center gap-2">
        <h5 className="text-sm font-semibold text-stone-text">{t("restoreCheck.zvol.title")}</h5>
        <InfoBubble tip={t("restoreCheck.zvol.titleHint")} />
      </div>
      <ul className="flex flex-col gap-1.5 text-caption">
        {zvols.map((z) => (
          <li key={z.dataset} className="flex flex-col gap-0.5">
            <span className="flex flex-wrap items-baseline gap-x-2">
              <span className="min-w-0 break-all font-mono text-stone-text" dir="ltr">
                {z.dataset}
              </span>
              <span className="text-stone-textMuted">{humanBytes(z.size)}</span>
              {z.change && <span className="text-stone-textMuted">{t(CHANGE_LABEL[z.change])}</span>}
            </span>
            {z.safety && (
              <span className="wrap-break-word text-stone-textMuted">
                {t("restoreCheck.zvol.safety").replace("{name}", `${z.safety}…`)} {t("restoreCheck.zvol.safetyStamp")}
              </span>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}
