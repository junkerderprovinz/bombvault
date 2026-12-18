import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  downloadRecoveryKit,
  getSettings,
  getTimeline,
  putSettings,
  type BackupItem,
  type Settings,
} from "../../lib/api";
import { nextCronFires } from "../../lib/cron";
import { useT } from "../../lib/i18n";
import { tLtr } from "../../lib/ltrFragments";
import { formatRecent } from "../../lib/reltime";
import { keptBackups, pillBar } from "../../lib/selfBackup";
import { useToast } from "../../lib/toast";
import { useLocalName } from "../../lib/useLocalName";
import { offsiteTargetLabel, useOffsiteTargets } from "../../lib/useOffsiteTargets";
import { Card } from "../../pages/settings/shared";
import { Button } from "../Button";
import { formatCadence } from "../CadenceBuilder";
import { IconDownload, IconTabRecovery } from "../navGlyphs";
import { InfoBubble } from "../InfoBubble";
import { Toggle } from "../Toggle";

type T = ReturnType<typeof useT>["t"];

type SaveState = "idle" | "saving";

function Lock() {
  return (
    <svg className="glim-backup-lock" width="22" height="22" viewBox="0 0 24 24" aria-hidden>
      <path d="M7 10V7a5 5 0 0 1 10 0v3" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" />
      <rect x="4" y="10" width="16" height="12" rx="2.5" fill="currentColor" />
    </svg>
  );
}

function Pills({ kept, keep, on }: { kept: number; keep: number; on: boolean }) {
  const { slots, filled, next } = pillBar(kept, keep, on);
  return (
    <span aria-hidden className="glim-self-pills">
      {Array.from({ length: slots }, (_, i) => (
        <span key={i} className={i < filled ? "glim-self-pill glim-self-pill-on" : i === filled && next ? "glim-self-pill glim-self-pill-next" : "glim-self-pill"} />
      ))}
    </span>
  );
}

function Tile({ label, hint, children }: { label: string; hint?: string; children: React.ReactNode }) {
  return (
    <div className="glim-self-tile">
      <span className="glim-self-tile-label">
        {label}
        {hint && <InfoBubble tip={hint} />}
      </span>
      {children}
    </div>
  );
}

/** The newest run's time and the next fire of the schedule, as one line. */
function statusLine(t: T, lang: string, item: BackupItem | undefined, on: boolean): string {
  const last = item && item.lastBackup > 0 ? t("autoBackupCard.selfLast").replace("{when}", formatRecent(item.lastBackup, lang)) : t("autoBackupCard.selfNone");
  const spec = item?.effectiveSchedule.kind !== "none" ? item?.effectiveSchedule.spec : "";
  const next = on && spec ? nextCronFires(spec, 1)?.[0] : undefined;
  if (!next) return last;
  return `${last} · ${t("autoBackupCard.selfNext").replace("{when}", formatRecent(Math.floor(next.getTime() / 1000), lang))}`;
}

// ConfigSettingsCard is the self-backup card: the switch with the last and
// next run and the bar of kept backups, what the schedule and the storage
// locations say, and the recovery kit that opens the backups on a new server.
// Schedule, locations and the keep rule are edited in Settings.
export function ConfigSettingsCard({
  t,
  settings,
  setSettings,
  hueIndex,
  item,
}: {
  t: T;
  settings: Settings;
  setSettings: (updater: (prev: Settings) => Settings) => void;
  /** Rainbow position for this card's heading notch. */
  hueIndex?: number;
  /** The self-backup's entry, which knows its last run and its schedule. */
  item?: BackupItem;
}) {
  const { push } = useToast();
  const { lang } = useT();
  const navigate = useNavigate();
  const [, setSaveState] = useState<SaveState>("idle");
  const [shake, setShake] = useState(0);
  const [kept, setKept] = useState<number | null>(null);

  useEffect(() => {
    let alive = true;
    getTimeline("config", "config")
      .then((res) => {
        if (alive && res.ok) setKept(keptBackups(res.places ?? [], res.rows ?? []));
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [item?.lastBackup]);

  function refused(enabled: boolean, message: string) {
    setSaveState("idle");
    setSettings((prev) => ({ ...prev, configEnabled: !enabled }));
    setShake((n) => n + 1);
    push(message, "fail");
  }

  async function persist(enabled: boolean) {
    setSaveState("saving");
    try {
      // Merge into freshly fetched settings: a PUT of this page's mount-time
      // copy would revert schedule, off-site and path changes made in Settings.
      const latest = await getSettings();
      // A failed fetch comes back as {ok:false}, not a throw. Saving the stale
      // copy instead would cause exactly that revert, so give up.
      if (!latest.ok) {
        refused(enabled, latest.error ?? t("config.loadSettingsFailed"));
        return;
      }
      const merged: Settings = {
        ...latest.settings,
        configEnabled: enabled,
      };
      const res = await putSettings(merged);
      if (res.ok) {
        setSaveState("idle");
        // The shell shows or hides the section by this switch.
        window.dispatchEvent(new Event("bv:settings-changed"));
        push(t("settings.saved"), "success");
      } else {
        refused(enabled, res.error ?? t("common.saveFailed"));
      }
    } catch (err) {
      refused(enabled, err instanceof Error ? err.message : t("common.saveFailed"));
    }
  }

  const on = settings.configEnabled;
  const keep = settings.ownRetention?.config?.keepLast ?? settings.retentionKeepLast ?? 0;
  const localName = useLocalName("config");
  const targets = useOffsiteTargets("config");
  const places = [localName, ...targets.map(offsiteTargetLabel)].filter(Boolean);
  const effective = item?.effectiveSchedule;
  const cadence = effective && effective.kind !== "none" && effective.spec ? formatCadence(effective.spec, t, lang) : "";

  return (
    <Card title={t("config.settingsTitle")} hint={t("config.settingsHint")} hueIndex={hueIndex}>
      <div className="flex flex-col gap-4">
        {/* Saves on change, like every other toggle in the app. */}
        <div className="glim-self-band">
          <Toggle
            key={shake}
            hideLabel
            label={t("config.enabled")}
            checked={on}
            onChange={(v) => {
              setSettings((prev) => ({ ...prev, configEnabled: v }));
              void persist(v);
            }}
            className={shake ? "glim-shake" : ""}
          />
          <div className="glim-self-head">
            <p className="glim-self-title">
              {on ? t("autoBackupCard.selfOn") : t("autoBackupCard.selfOff")}
              <InfoBubble tip={tLtr(t, "config.enabledHint")} />
            </p>
            <p className="glim-self-sub">{statusLine(t, lang, item, on)}</p>
          </div>
          {kept !== null && (
            <div className="glim-self-kept">
              <Pills kept={kept} keep={keep} on={on} />
              <span className="glim-self-sub">
                {keep > 0
                  ? t("autoBackupCard.selfKept").replace("{n}", String(Math.min(kept, keep))).replace("{total}", String(keep))
                  : t("autoBackupCard.selfKeptOnly").replace("{n}", String(kept))}
              </span>
            </div>
          )}
        </div>

        {on && (
          <div className="glim-self-tiles">
            <Tile label={t("autoBackupCard.tileSchedule")}>
              <span className="glim-self-value">{cadence || t("autoBackupCard.scheduleOff")}</span>
            </Tile>
            <Tile label={t("autoBackupCard.tilePlaces")} hint={`${t("config.pathMoved")} ${t("config.offsiteMoved")}`}>
              {places.length > 0 ? (
                <span className="glim-self-chips">
                  {places.map((place) => (
                    <span key={place} className="glim-self-chip">
                      {place}
                    </span>
                  ))}
                </span>
              ) : (
                <span className="glim-self-value">{t("autoBackupCard.noPlaces")}</span>
              )}
            </Tile>
            <Tile label={t("autoBackupCard.tileKeep")} hint={t("autoBackupCard.keepHint")}>
              <span className="glim-self-value">{keep > 0 ? t("autoBackupCard.keepValue", keep) : t("placement.followsDefault")}</span>
            </Tile>
          </div>
        )}

        <div className="glim-backup-band">
          <Lock />
          <div className="glim-backup-band-text">
            <p className="glim-backup-band-title">{t("autoBackupCard.kitTitle")}</p>
            <p className="glim-backup-band-info">{t("autoBackupCard.kitLine")}</p>
          </div>
          <Button
            label={t("recovery.download")}
            labelKey="recovery.download"
            glyph={<IconDownload />}
            onClick={() => {
              void downloadRecoveryKit().then((error) => {
                if (error) push(error, "fail");
              });
            }}
          />
        </div>

        <div className="glim-backup-actions">
          <Button
            label={t("autoBackupCard.emergency")}
            labelKey={null}
            glyph={<IconTabRecovery />}
            onClick={() => navigate("/restore")}
          />
        </div>
      </div>
    </Card>
  );
}
