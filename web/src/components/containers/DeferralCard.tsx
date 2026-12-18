import { useId, useRef, useState } from "react";
import { setDeferral, type ActivityPreset, type AtDeadline, type DeferralPatch, type DeferralPolicy, type DeferredBackup } from "../../lib/api";
import { deferralSentence } from "../../lib/deferral";
import { useT } from "../../lib/i18n";
import { useToast } from "../../lib/toast";
import { useDebouncedSave } from "../../lib/useDebouncedSave";
import { useReveal } from "../../lib/useReveal";
import { Card, ToggleRow } from "../../pages/settings/shared";
import { UnitField } from "../glim-local/UnitField";
import { RateHint } from "../RateField";
import { RevealInput } from "../RevealInput";
import { SelectField } from "../SelectField";
import { Selector } from "../Selector";
import { Rows, SettingRow } from "../storage/rows";
import { TimePicker } from "../TimePicker";

/** What a container that never saved a policy starts from, as the server
 *  has it. */
export const DEFAULT_DEFERRAL: DeferralPolicy = {
  retryMin: 30,
  windowFrom: "",
  windowTo: "",
  maxHours: 12,
  atDeadline: "give-up",
  preset: "",
  apiKeySet: false,
  pausedMin: 0,
  failOpen: true,
  netKiB: 0,
  netMin: 5,
};

// The media servers have their own names in every language.
const PRESETS: { value: ActivityPreset; name?: string }[] = [
  { value: "" },
  { value: "plex", name: "Plex" },
  { value: "jellyfin", name: "Jellyfin" },
  { value: "emby", name: "Emby" },
];

const NEW_WINDOW = { windowFrom: "00:00", windowTo: "08:00" };
const NEW_NET_KIB = 100;

const FIELD = "rounded-control bg-stone-surface2 text-stone-text text-sm px-3 py-1.5 w-full glim-field-focus";

function clamp(n: number, lo: number, hi: number): number {
  return Math.min(hi, Math.max(lo, Number.isFinite(n) ? Math.round(n) : lo));
}

/** The policy as the server takes it, with every number inside its limits. */
function patchOf(p: DeferralPolicy): DeferralPatch {
  return {
    retryMin: clamp(p.retryMin, 5, 720),
    windowFrom: p.windowFrom,
    windowTo: p.windowTo,
    maxHours: clamp(p.maxHours, 1, 168),
    atDeadline: p.atDeadline,
    preset: p.preset,
    pausedMin: clamp(p.pausedMin, 0, 1440),
    failOpen: p.failOpen,
    netKiB: clamp(p.netKiB, 0, 1 << 20),
    netMin: clamp(p.netMin, 1, 60),
  };
}

/**
 * DeferralCard sets how a container's backup waits while its app is busy: a
 * media server asked whether anybody watches, the container's own traffic,
 * and when a waiting backup is tried again and until when. Every change saves
 * the whole policy, 800 ms after the last one, the way the commands above it
 * save; a failed save keeps what was typed and says so.
 */
export function DeferralCard({
  name,
  initial,
  waiting,
  hueIndex,
}: {
  name: string;
  initial: DeferralPolicy;
  /** The backup that waits now, if any. */
  waiting?: DeferredBackup;
  hueIndex: number;
}) {
  const { t } = useT();
  const { push } = useToast();
  const { debouncedSave } = useDebouncedSave();
  const reveal = useReveal();
  const uid = useId();
  const [policy, setPolicy] = useState(initial);
  const [apiKey, setApiKey] = useState("");
  const latest = useRef(initial);
  const oneShot = useRef<Pick<DeferralPatch, "apiKey" | "apiKeyClear">>({});
  // The rate the switch brings back after it was off.
  const [lastKiB, setLastKiB] = useState(initial.netKiB > 0 ? initial.netKiB : NEW_NET_KIB);

  async function save(next: DeferralPatch): Promise<boolean> {
    try {
      const res = await setDeferral(name, next);
      if (res.ok) {
        push(t("settings.saved"), "success");
        return true;
      }
      push(res.error ?? t("settings.error"), "fail");
    } catch (err) {
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
    }
    return false;
  }

  // The key and its removal go out once, with whichever save fires next, so
  // an edit right after them does not drop them.
  function saveSoon(next: DeferralPolicy) {
    latest.current = next;
    debouncedSave(() => {
      const extra = oneShot.current;
      oneShot.current = {};
      void save({ ...patchOf(latest.current), ...extra }).then((ok) => {
        if (ok && extra.apiKey) setPolicy((p) => ({ ...p, apiKeySet: true }));
      });
    });
  }

  function change(patch: Partial<DeferralPolicy>, clearKey = false) {
    const next = { ...policy, ...patch };
    setPolicy(next);
    if (clearKey) oneShot.current = { apiKeyClear: true };
    saveSoon(next);
  }

  function changeKey(value: string) {
    setApiKey(value);
    const key = value.trim();
    if (key === "") {
      delete oneShot.current.apiKey;
      return;
    }
    oneShot.current = { ...oneShot.current, apiKey: key };
    saveSoon(policy);
  }

  const preset = policy.preset;
  const windowOn = policy.windowFrom !== "";
  const netOn = policy.netKiB > 0;
  const needsKey = preset === "jellyfin" || preset === "emby";

  return (
    <Card title={t("deferral.title")} hint={t("deferral.hint")} hueIndex={hueIndex}>
      <Rows>
        <SettingRow
          label={t("deferral.preset")}
          hint={t("deferral.presetHint")}
          htmlFor={`${uid}-preset`}
          note={preset === "plex" ? t("deferral.plexToken") : undefined}
          newId="deferral-preset"
        >
          <SelectField
            id={`${uid}-preset`}
            label={t("deferral.preset")}
            value={preset}
            onChange={(value) => {
              // Without a server to ask, a stored key has nothing to open.
              change({ preset: value, apiKeySet: value === "" ? false : policy.apiKeySet }, value === "");
              if (value === "") setApiKey("");
            }}
            options={PRESETS.map((p) => ({ value: p.value, label: p.name ?? t("deferral.presetNone") }))}
            className={`${FIELD} w-48`}
          />
        </SettingRow>
        {needsKey && (
          <SettingRow label={t("deferral.apiKey")} hint={t("deferral.apiKeyHint")} htmlFor={`${uid}-key`}>
            <RevealInput
              {...reveal}
              id={`${uid}-key`}
              value={apiKey}
              onChange={(e) => changeKey(e.target.value)}
              spellCheck={false}
              autoComplete="off"
              placeholder={policy.apiKeySet ? t("cloud.secretSet") : ""}
              wrapperClassName="w-72 max-w-full"
              className={FIELD}
            />
          </SettingRow>
        )}
        {preset !== "" && (
          <>
            <SettingRow label={t("unitFields.paused")} hint={t("deferral.pausedHint")} htmlFor={`${uid}-paused`} narrow>
              <UnitField
                id={`${uid}-paused`}
                min={0}
                max={1440}
                value={policy.pausedMin}
                label={t("unitFields.paused")}
                unit={t("unitFields.unitMin")}
                onChange={(n) => change({ pausedMin: Math.min(1440, Math.max(0, n)) })}
              />
            </SettingRow>
            <div className="py-3">
              <ToggleRow
                label={t("deferral.failOpen")}
                hint={t("deferral.failOpenHint")}
                checked={policy.failOpen}
                onChange={(on) => change({ failOpen: on })}
              />
            </div>
          </>
        )}
        <div data-new="deferral-net" className="py-3">
          <ToggleRow
            label={t("deferral.net")}
            hint={t("deferral.netHint")}
            checked={netOn}
            onChange={(on) => change({ netKiB: on ? lastKiB : 0 })}
          />
        </div>
        {netOn && (
          <>
            <SettingRow label={t("unitFields.netKiB")} hint={t("deferral.netKiBHint")} htmlFor={`${uid}-kib`} narrow>
              <RateHint kib={policy.netKiB} />
              <UnitField
                id={`${uid}-kib`}
                min={1}
                max={1 << 20}
                value={policy.netKiB}
                label={t("unitFields.netKiB")}
                unit="KiB/s"
                onChange={(n) => {
                  const kib = Math.min(1 << 20, Math.max(1, n));
                  setLastKiB(kib);
                  change({ netKiB: kib });
                }}
              />
            </SettingRow>
            <SettingRow label={t("unitFields.netMin")} hint={t("deferral.netMinHint")} htmlFor={`${uid}-netmin`} narrow>
              <UnitField
                id={`${uid}-netmin`}
                min={1}
                max={60}
                value={policy.netMin}
                label={t("unitFields.netMin")}
                unit={t("unitFields.unitMin")}
                onChange={(n) => change({ netMin: Math.min(60, Math.max(1, n)) })}
              />
            </SettingRow>
          </>
        )}
        <SettingRow label={t("unitFields.retryMin")} hint={t("deferral.retryMinHint")} htmlFor={`${uid}-retry`} newId="deferral-retry" narrow>
          <UnitField
            id={`${uid}-retry`}
            min={5}
            max={720}
            value={policy.retryMin}
            label={t("unitFields.retryMin")}
            unit={t("unitFields.unitMin")}
            onChange={(n) => change({ retryMin: Math.min(720, Math.max(5, n)) })}
          />
        </SettingRow>
        <div className="py-3">
          <ToggleRow
            label={t("deferral.window")}
            hint={t("deferral.windowHint")}
            checked={windowOn}
            onChange={(on) => change(on ? NEW_WINDOW : { windowFrom: "", windowTo: "" })}
          />
        </div>
        {windowOn && (
          <SettingRow label={t("deferral.windowTimes")} hint={t("deferral.windowTimesHint")}>
            <TimePicker
              label={t("deferral.windowStart")}
              value={policy.windowFrom}
              onChange={(windowFrom) => change({ windowFrom })}
              hueIndex={hueIndex}
            />
            <span className="text-sm text-stone-textSub">{t("deferral.windowAnd")}</span>
            <TimePicker
              label={t("deferral.windowEnd")}
              value={policy.windowTo}
              onChange={(windowTo) => change({ windowTo })}
              hueIndex={hueIndex}
            />
          </SettingRow>
        )}
        <SettingRow label={t("unitFields.maxHours")} hint={t("deferral.maxHoursHint")} htmlFor={`${uid}-hours`} narrow>
          <UnitField
            id={`${uid}-hours`}
            min={1}
            max={168}
            value={policy.maxHours}
            label={t("unitFields.maxHours")}
            unit={t("unitFields.unitHours")}
            onChange={(n) => change({ maxHours: Math.min(168, Math.max(1, n)) })}
          />
        </SettingRow>
        <SettingRow label={t("deferral.atDeadline")} hint={t("deferral.atDeadlineHint")}>
          <Selector
            items={[
              { id: "give-up", label: t("deferral.giveUp") },
              { id: "back-up", label: t("deferral.backUp") },
            ]}
            label={t("deferral.atDeadline")}
            size="sm"
            inline
            select="one"
            activation="manual"
            active={policy.atDeadline}
            onChange={(id) => change({ atDeadline: id as AtDeadline })}
          />
        </SettingRow>
      </Rows>
      {waiting && (
        <p className="mt-3 text-xs text-statusWarn" role="status">
          {deferralSentence(t, waiting)}
        </p>
      )}
    </Card>
  );
}
