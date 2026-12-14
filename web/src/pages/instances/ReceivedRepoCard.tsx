// A received repository is one another BombVault pushes off-site copies to:
// snapshots per source, last-received time, an independent restic check on
// this hardware and the dead man's switch. It is opened read-only with the
// sending instance's restic password, which the server fetches over the
// pairing group and never shows.
import { useEffect, useState, type CSSProperties } from "react";
import { EmptyState } from "@glimstone/react/EmptyState";

import { Badge } from "../../components/Badge";
import { Button } from "../../components/Button";
import { IconInfo } from "../../components/glyphs";
import { InfoBubble } from "../../components/InfoBubble";
import { EXACT_CADENCE_MODES } from "../../components/CadenceBuilder";
import { NumberField } from "../../components/NumberField";
import { PlanButton } from "../../components/PlanButton";
import { SelectField } from "../../components/SelectField";
import { Rows, SettingRow } from "../../components/storage/rows";
import { Toggle } from "../../components/Toggle";
import {
  checkReceivedRepo,
  createReceivedRepo,
  deleteReceivedRepo,
  receiverInventory,
  updateReceivedRepo,
} from "../../lib/api";
import type { ReceivedRepoInput, ReceivedRepoStatus, ReceiverInventory } from "../../lib/api";
import { hueVars } from "../../lib/appearance";
import { dbDumpNameOf, isDbDumpIdentity } from "../../lib/dbdump";
import { humanBytes } from "../../lib/forecast";
import { useT } from "../../lib/i18n";
import { relativeTime } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { credSetLabel, useCloudCredSets } from "../../lib/useCloudCredSets";
import { useIsDesktop } from "../../lib/useMediaQuery";
import { ToggleRow } from "../settings/shared";
import { InstanceWindow } from "./InstanceWindow";
import { MemberField } from "./MemberField";
import { dateLocale } from "../../lib/dateLocale";
import { EmptyArt } from "../../components/emptyArt";

const DEFAULT_CHECK_CADENCE = "daily 04:00";

type T = ReturnType<typeof useT>["t"];

/** The name a received item goes by: its identity tag, or the dumps of a
 *  container in words. */
function itemLabel(item: string, t: T): string {
  if (isDbDumpIdentity(item)) return t("dbdump.retentionItem").replace("{name}", dbDumpNameOf(item));
  return item || "-";
}

function fmtReceived(iso: string, t: T): string {
  if (!iso) return t("receiver.never");
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString(dateLocale());
}

function InventoryPanel({ repo, t }: { repo: ReceivedRepoStatus; t: T }) {
  const [inv, setInv] = useState<ReceiverInventory | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const isDesktop = useIsDesktop();

  useEffect(() => {
    let active = true;
    setLoading(true);
    setError(null);
    receiverInventory(repo.id)
      .then((res) => {
        if (!active) return;
        if (res.ok && res.inventory) setInv(res.inventory);
        else setError(res.error ?? t("receiver.inventoryError"));
      })
      .catch((err) => {
        if (active) setError(err instanceof Error ? err.message : t("receiver.inventoryError"));
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [repo.id, t]);

  if (loading) {
    return <p className="py-3 text-xs text-stone-textMuted">{t("receiver.inventoryLoading")}</p>;
  }
  if (error) {
    return <p className="py-3 text-xs text-statusFail wrap-break-word">{error}</p>;
  }
  if (!inv || inv.sources.length === 0) {
    return <EmptyState nested glyph={<EmptyArt name="backups" />} title={t("receiver.inventoryEmpty")} />;
  }

  // Four columns do not fit a phone's card, and a table that scrolls sideways
  // hides the date and the size, so there each source is a short block.
  if (!isDesktop) {
    const { sources, ...totals } = inv;
    const rows = [
      ...sources.map((s) => ({ ...s, name: itemLabel(s.item, t) })),
      { ...totals, name: t("receiver.total"), host: "" },
    ];
    return (
      <div className="mt-2">
        <Rows as="ul">
          {rows.map((r, i) => (
            <SettingRow
              key={`${r.host}/${r.name}/${i}`}
              as="li"
              label={r.host ? `${r.name} · ${r.host}` : r.name}
              note={
                <>
                  <span className="text-stone-textSub">
                    {t("receiver.snapshotsCount", r.snapshotCount)} · <span className="font-mono">{humanBytes(r.totalSize)}</span>
                  </span>
                  <span>
                    {t("receiver.colLastReceived")}: {fmtReceived(r.lastReceived, t)}
                  </span>
                </>
              }
            />
          ))}
        </Rows>
      </div>
    );
  }

  return (
    <div className="mt-2 overflow-x-auto">
      <table className="w-full text-xs">
        <thead>
          <tr className="text-stone-textMuted text-start">
            <th className="font-medium py-1.5 pe-3">{t("receiver.colSource")}</th>
            <th className="font-medium py-1.5 pe-3 text-end">{t("receiver.colSnapshots")}</th>
            <th className="font-medium py-1.5 pe-3">{t("receiver.colLastReceived")}</th>
            <th className="font-medium py-1.5 text-end">{t("receiver.colSize")}</th>
          </tr>
        </thead>
        <tbody>
          {inv.sources.map((s, i) => (
            <tr key={`${s.host}/${s.item}/${i}`} className="border-t border-stone-border">
              <td className="py-1.5 pe-3 text-stone-text">
                <span className="font-medium">{itemLabel(s.item, t)}</span>
                {s.host && <span className="text-stone-textMuted"> · {s.host}</span>}
              </td>
              <td className="py-1.5 pe-3 text-end text-stone-textSub font-mono">{s.snapshotCount}</td>
              <td className="py-1.5 pe-3 text-stone-textSub">{fmtReceived(s.lastReceived, t)}</td>
              <td className="py-1.5 text-end text-stone-textSub font-mono">{humanBytes(s.totalSize)}</td>
            </tr>
          ))}
        </tbody>
        <tfoot>
          <tr className="border-t border-stone-border text-stone-text">
            <td className="py-1.5 pe-3 font-medium">{t("receiver.total")}</td>
            <td className="py-1.5 pe-3 text-end font-mono">{inv.snapshotCount}</td>
            <td className="py-1.5 pe-3 text-stone-textSub">{fmtReceived(inv.lastReceived, t)}</td>
            <td className="py-1.5 text-end font-mono">{humanBytes(inv.totalSize)}</td>
          </tr>
        </tfoot>
      </table>
    </div>
  );
}

export function ReceivedRepoCard({
  repo,
  t,
  onRefresh,
  onEdit,
  index,
}: {
  repo: ReceivedRepoStatus;
  t: T;
  onRefresh: () => void;
  onEdit: () => void;
  /** Position in the list, which picks the card's rainbow hue. */
  index: number;
}) {
  const [open, setOpen] = useState(false);
  const [deepCheck, setDeepCheck] = useState(false);
  const [checking, setChecking] = useState(false);
  const [removing, setRemoving] = useState(false);
  const { push } = useToast();
  // Removing only drops the monitoring entry and leaves the repo on disk, so a
  // two-click inline confirm is enough.
  const [confirmRemove, setConfirmRemove] = useState(false);
  // Bumped on a failure and used as the button key, so the shake replays.
  const [shakeCheck, setShakeCheck] = useState(0);
  const [shakeRemove, setShakeRemove] = useState(0);

  // The outcome is only a toast: onRefresh() reloads the repo, and its badge
  // and "last checked" line carry the lasting result.
  async function handleCheck() {
    setChecking(true);
    try {
      const res = await checkReceivedRepo(repo.id, deepCheck);
      if (res.ok && res.result) {
        if (res.result.ok) push(t("receiver.checkOk"), "success");
        else {
          push(res.result.error || t("receiver.checkFailed"), "fail");
          setShakeCheck((n) => n + 1);
        }
      } else {
        push(res.error ?? t("receiver.checkFailed"), "fail");
        setShakeCheck((n) => n + 1);
      }
      onRefresh();
    } catch (err) {
      push(err instanceof Error ? err.message : t("receiver.checkFailed"), "fail");
      setShakeCheck((n) => n + 1);
    } finally {
      setChecking(false);
    }
  }

  async function handleRemove() {
    setRemoving(true);
    try {
      const res = await deleteReceivedRepo(repo.id);
      if (res.ok) {
        onRefresh();
        setConfirmRemove(false);
      } else {
        // The confirm stays armed, so the shake lands on a mounted button and a
        // retry needs no second click.
        push(res.error ?? t("receiver.saveError"), "fail");
        setShakeRemove((n) => n + 1);
      }
    } catch (err) {
      push(err instanceof Error ? err.message : t("receiver.saveError"), "fail");
      setShakeRemove((n) => n + 1);
    } finally {
      setRemoving(false);
    }
  }

  const checkTone = repo.lastCheckOk === null ? "neutral" : repo.lastCheckOk ? "ok" : "fail";
  const checkLabel =
    repo.lastCheckOk === null
      ? t("receiver.checkNever")
      : repo.lastCheckOk
      ? t("receiver.checkOk")
      : t("receiver.checkFailed");

  return (
    <div
      style={{ ...hueVars(index), "--row-i": String(index) } as CSSProperties}
      // No glim-active: a check is a quick request, not a
      // tracked backup or restore job.
      className="relative overflow-hidden bg-stone-ground rounded-card p-4 flex flex-col gap-3 glim-hue glim-stagger-row"
    >
      <div className="flex items-start gap-3 flex-wrap">
        <div className="flex-1 min-w-0 max-md:basis-full">
          <div className="flex items-center gap-2 flex-wrap">
            <span className="font-semibold text-stone-text text-sm truncate max-md:whitespace-normal max-md:wrap-break-word">{repo.name}</span>
            {!repo.enabled && <Badge tone="neutral">{t("receiver.monitoringOff")}</Badge>}
            {repo.enabled &&
              (repo.reachable ? (
                <Badge tone="ok">{t("receiver.reachable")}</Badge>
              ) : (
                <Badge tone="fail">{t("receiver.unreachable")}</Badge>
              ))}
            <Badge tone={checkTone}>{checkLabel}</Badge>
            {repo.needsPairing && (
              <Badge tone="warn">
                {t("pairing.pairAgain")}
                <InfoBubble tip={t("pairing.pairAgainTip")} onAccent />
              </Badge>
            )}
          </div>
          <p dir="ltr" className="mt-1 text-xs font-mono text-stone-textMuted truncate text-start max-md:whitespace-normal max-md:break-all">{repo.repo}</p>
        </div>

        <div className="text-end shrink-0 max-md:text-start">
          <p className="text-xs text-stone-textMuted">{t("receiver.lastReceived")}</p>
          <p className="text-xs text-stone-textSub">{fmtReceived(repo.lastReceived, t)}</p>
          <p className="text-xs text-stone-textMuted mt-0.5">
            {t("receiver.snapshotsCount", repo.snapshotCount)}
          </p>
        </div>
      </div>

      {repo.lastCheckAt > 0 && (
        <p className="text-xs text-stone-textMuted">
          {t("receiver.lastChecked").replace("{time}", relativeTime(t, repo.lastCheckAt))}
          {repo.lastCheckOk === false && repo.lastCheckError && (
            <span className="text-statusFail"> · {repo.lastCheckError}</span>
          )}
        </p>
      )}

      {/* A received repo's password derives from the sending instance's
          APP_KEY, which is the first wall anyone debugging a failed check from
          a shell on this box runs into. */}
      {repo.lastCheckOk === false && (
        <p className="text-xs text-stone-textSub wrap-break-word">{t("receiver.checkFailedHelp")}</p>
      )}

      <div className="flex flex-wrap items-center justify-end gap-2">
        <Button
          label={t("receiver.details")}
          labelKey="receiver.details"
          tone="neutral"
          onClick={() => setOpen(true)}
          glyph={<IconInfo />}
        />
        <Button
          label={t("receiver.edit")}
          labelKey="receiver.edit"
          tone="neutral"
          onClick={onEdit}
        />
        {/* A text button rather than an icon: the two-click confirm needs a
            label to flip. */}
        {confirmRemove ? (
          <Button
            key={shakeRemove}
            label={t("receiver.confirmRemove")}
            labelKey="receiver.confirmRemove"
            tone="neutral"
            onClick={() => void handleRemove()}
            disabled={removing}
            busy={removing}
            title={removing ? t("receiver.removing") : undefined}
            className={shakeRemove ? "glim-shake" : ""}
          />
        ) : (
          <Button
            label={t("receiver.remove")}
            labelKey="receiver.remove"
            tone="neutral"
            onClick={() => setConfirmRemove(true)}
          />
        )}
        <span className="flex items-center gap-3">
          <Toggle
            checked={deepCheck}
            onChange={setDeepCheck}
            disabled={checking}
            label={t("receiver.deepCheck")}
          />
          <Button
            key={shakeCheck}
            label={t("receiver.checkNow")}
            labelKey="receiver.checkNow"
            tone="neutral"
            onClick={() => void handleCheck()}
            disabled={checking}
            busy={checking}
            title={checking ? t("dashboard.checking") : undefined}
            className={shakeCheck ? "glim-shake" : ""}
          />
        </span>
      </div>

      {open && (
        <InstanceWindow
          title={t("receiver.inventoryTitle")}
          facts={repo.name}
          onClose={() => setOpen(false)}
          footer={<Button label={t("common.done")} labelKey="common.done" tone="accent" onClick={() => setOpen(false)} />}
        >
          <InventoryPanel repo={repo} t={t} />
        </InstanceWindow>
      )}
    </div>
  );
}

export function ReceiverDialog({
  initial,
  member = "",
  t,
  onClose,
  onSaved,
}: {
  /** null = create; a status row = edit that repo. */
  initial: ReceivedRepoStatus | null;
  /** The sending instance a new repo starts with. */
  member?: string;
  t: T;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { push } = useToast();
  const [name, setName] = useState(initial?.name ?? "");
  const [repo, setRepo] = useState(initial?.repo ?? "");
  const [memberId, setMemberId] = useState(initial ? "" : member);
  const [credsRef, setCredsRef] = useState(initial?.credsRef ?? "");
  const credSets = useCloudCredSets();
  const [deadManHours, setDeadManHours] = useState(initial?.deadManHours ?? 26);
  // The server reads a blank cadence as this one, and the picker reads blank as off.
  const [checkCadence, setCheckCadence] = useState(initial?.checkCadence || DEFAULT_CHECK_CADENCE);
  const [readDataPercent, setReadDataPercent] = useState(initial?.readDataPercent ?? 0);
  const [enabled, setEnabled] = useState(initial?.enabled ?? true);
  const [saving, setSaving] = useState(false);
  const [shake, setShake] = useState(0);

  const editing = initial !== null;
  // An edit of a paired repo may keep its pairing; a new repo, or one from
  // before pairing, needs its sending instance.
  const keepPairing = editing && !initial.needsPairing;
  const memberOk = memberId !== "" || keepPairing;
  const canSave = name.trim() !== "" && repo.trim() !== "" && memberOk && !saving;

  // The dialog closes on success, so a toast is the only notice either way.
  async function handleSave() {
    if (name.trim() === "") {
      push(t("receiver.nameRequired"), "fail");
      setShake((n) => n + 1);
      return;
    }
    if (repo.trim() === "") {
      push(t("receiver.repoRequired"), "fail");
      setShake((n) => n + 1);
      return;
    }
    if (!memberOk) {
      push(t("receiver.memberRequired"), "fail");
      setShake((n) => n + 1);
      return;
    }
    setSaving(true);
    const input: ReceivedRepoInput = {
      name: name.trim(),
      repo: repo.trim(),
      memberId,
      credsRef,
      deadManHours: Number.isFinite(deadManHours) ? deadManHours : 26,
      checkCadence: checkCadence.trim(),
      readDataPercent: Math.max(0, Math.min(100, Number.isFinite(readDataPercent) ? readDataPercent : 0)),
      enabled,
      sortOrder: initial?.sortOrder ?? 0,
    };
    try {
      const res = editing
        ? await updateReceivedRepo(initial.id, input)
        : await createReceivedRepo(input);
      if (res.ok) {
        push(t("settings.saved"), "success");
        onSaved();
      } else {
        push(res.error ?? t("receiver.saveError"), "fail");
        setShake((n) => n + 1);
      }
    } catch (err) {
      push(err instanceof Error ? err.message : t("receiver.saveError"), "fail");
      setShake((n) => n + 1);
    } finally {
      setSaving(false);
    }
  }

  const inputCls =
    "rounded-control bg-stone-surface2 text-stone-text text-sm px-3 py-1.5 glim-field-focus";

  return (
    <InstanceWindow
      title={editing ? t("receiver.editTitle") : t("receiver.addTitle")}
      onClose={onClose}
      footer={
        <>
          <Button
            label={t("files.cancel")}
            labelKey="files.cancel"
            tone="neutral"
            onClick={onClose}
            disabled={saving}
          />
          <Button
            key={shake}
            label={t("settings.save")}
            labelKey="settings.save"
            tone="accent"
            onClick={() => void handleSave()}
            disabled={!canSave}
            busy={saving}
            title={saving ? t("common.saving") : undefined}
            className={shake ? "glim-shake" : ""}
          />
        </>
      }
    >
      <Rows>
        <SettingRow label={t("receiver.name")} htmlFor="bv-receiver-name">
          <input
            id="bv-receiver-name"
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            spellCheck={false}
            autoComplete="off"
            placeholder="tower off-site"
            className={`${inputCls} w-72 max-w-full`}
          />
        </SettingRow>

        <MemberField
          t={t}
          label={t("receiver.member")}
          value={memberId}
          onChange={setMemberId}
          keepOption={keepPairing}
          onPickLocation={setRepo}
        />

        <SettingRow label={t("receiver.repoLocation")} hint={t("receiver.repoLocationHint")} htmlFor="bv-receiver-repo">
          <input
            id="bv-receiver-repo"
            type="text"
            value={repo}
            onChange={(e) => setRepo(e.target.value)}
            spellCheck={false}
            autoComplete="off"
            placeholder="rest:http://192.168.x.x:8000/tower-containers"
            dir="ltr"
            className={`${inputCls} w-72 max-w-full font-mono text-start`}
          />
        </SettingRow>

        <SettingRow label={t("offsite.targets.credsLabel")} hint={t("receiver.credsHint")} htmlFor="bv-receiver-creds">
          <SelectField
            id="bv-receiver-creds"
            value={credsRef}
            onChange={setCredsRef}
            label={t("offsite.targets.credsLabel")}
            options={[
              { value: "", label: t("receiver.credsNone") },
              ...credSets.map((c) => ({ value: c.id, label: credSetLabel(t, c) })),
            ]}
            className={inputCls}
          />
        </SettingRow>

        <SettingRow label={t("receiver.deadManHours")} hint={t("receiver.deadManHoursHint")} htmlFor="bv-receiver-deadman">
          <NumberField
            id="bv-receiver-deadman"
            wrapperClassName="w-28"
            min={1}
            value={deadManHours}
            onChange={(e) => setDeadManHours(parseInt(e.target.value, 10))}
            className={`${inputCls} w-full`}
          />
        </SettingRow>

        <SettingRow label={t("receiver.readDataPercent")} htmlFor="bv-receiver-readdata">
          <NumberField
            id="bv-receiver-readdata"
            wrapperClassName="w-28"
            min={0}
            max={100}
            value={readDataPercent}
            onChange={(e) => setReadDataPercent(parseInt(e.target.value, 10))}
            className={`${inputCls} w-full`}
          />
        </SettingRow>

        <div className="flex flex-col items-start gap-1.5 py-3 last:pb-0">
          <span className="flex items-center gap-1.5 text-sm text-stone-text">
            {t("receiver.checkCadence")}
            <InfoBubble tip={t("receiver.checkCadenceTip")} />
          </span>
          <PlanButton label={t("receiver.checkCadence")} value={checkCadence} onChange={setCheckCadence} modes={EXACT_CADENCE_MODES} />
        </div>
      </Rows>

      {/* ToggleRow puts the label at the start and the switch at the end,
          like every other settings row. */}
      <ToggleRow checked={enabled} onChange={setEnabled} label={t("receiver.enabledLabel")} />
    </InstanceWindow>
  );
}
