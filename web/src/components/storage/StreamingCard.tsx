import { componentText } from "@glimstone/core";
import { MultiSelect } from "@glimstone/react/MultiSelect";
import { RateField } from "../RateField";
import { MAX_TRAFFIC_KIB, MIN_TRAFFIC_KIB } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { useIsDesktop } from "../../lib/useMediaQuery";
import { useStreaming, type StreamingNumberKey, type StreamingState } from "../../lib/useStreaming";
import { Card, ToggleRow } from "../../pages/settings/shared";
import { UnitField } from "../glim-local/UnitField";
import { InfoBubble } from "../InfoBubble";
import { SettingRow } from "./rows";

const NUMBER_FIELDS: { key: StreamingNumberKey; label: "streaming.threshold" | "streaming.limit" | "streaming.hold"; hint: "streaming.thresholdHint" | "streaming.limitHint" | "streaming.holdHint"; min: number; max: number }[] = [
  { key: "thresholdKiB", label: "streaming.threshold", hint: "streaming.thresholdHint", min: MIN_TRAFFIC_KIB, max: MAX_TRAFFIC_KIB },
  { key: "limitKiB", label: "streaming.limit", hint: "streaming.limitHint", min: 1, max: 10000000 },
  { key: "holdMin", label: "streaming.hold", hint: "streaming.holdHint", min: 1, max: 120 },
];

/** StreamingFields are the media servers and the three numbers that say when
 *  a stream counts and how far a copy slows down for it. They rest while the
 *  throttle is off. */
function StreamingFields({ state }: { state: StreamingState }) {
  const { t, lang } = useT();
  const isDesktop = useIsDesktop();
  const { cfg, candidates, setNumber, setServers } = state;
  if (!cfg) return null;

  const off = !cfg.enabled;
  const gone = cfg.mediaServers.filter((name) => !candidates.some((c) => c.name === name));
  const options = [
    ...candidates.map((c) => ({ value: c.name, label: c.hostNetwork ? `${c.name} (${t("streaming.hostNetwork")})` : c.name })),
    ...gone.map((name) => ({ value: name, label: `${name} (${t("containers.notInstalled")})` })),
  ];

  const numbers = NUMBER_FIELDS.map(({ key, label, hint, min, max }) => {
    const field = {
      value: cfg[key],
      disabled: off,
      onChange: (n: number) => setNumber(key, Math.min(max, Math.max(min, n))),
    };
    const control =
      key === "holdMin" ? (
        <UnitField {...field} min={min} max={max} label={t(label)} unit={t("unitFields.unitMin")} />
      ) : (
        <RateField {...field} aria-label={t(label)} />
      );
    if (!isDesktop)
      return (
        <SettingRow key={key} label={t(label)} hint={t(hint)}>
          {control}
        </SettingRow>
      );
    return (
      <div
        key={key}
        data-search-row={t(label)}
        className="flex min-w-fit max-w-full flex-1 flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-(--radius-nested) bg-stone-surface2 px-3 py-2"
      >
        <span className="flex items-center gap-1.5 text-sm text-stone-text">
          {t(label)}
          <InfoBubble tip={t(hint)} />
        </span>
        <span className="ms-auto">{control}</span>
      </div>
    );
  });

  return (
    <>
      <SettingRow label={t("streaming.servers")} hint={t("streaming.serversHint")}>
        <div className="w-96 max-w-full">
          <MultiSelect
            label={t("streaming.servers")}
            hideLabel
            options={options}
            value={cfg.mediaServers}
            onChange={(names) => void setServers(names)}
            placeholder={t("streaming.pick")}
            disabled={off}
            text={componentText(lang).multiSelect}
          />
        </div>
      </SettingRow>

      {isDesktop ? <div className="flex flex-wrap gap-2">{numbers}</div> : numbers}
    </>
  );
}

/**
 * StreamingCard lets off-site copies give way to a media server's streams.
 * The media servers it picks also decide when such a container counts as idle
 * for a backup that waits for it. It is left out when the settings cannot be
 * read.
 */
export function StreamingCard({ hueIndex }: { hueIndex: number }) {
  const { t } = useT();
  const state = useStreaming(t);
  const { cfg, failed, streaming, busy, shake, pulse, toggle } = state;
  if (failed || !cfg) return null;
  return (
    <Card title={t("storage.streaming.title")} hint={t("storage.streaming.hint")} hueIndex={hueIndex}>
      <ToggleRow
        label={t("streaming.toggle")}
        hint={t("storage.streaming.toggleHint")}
        checked={cfg.enabled}
        onChange={(next) => void toggle(next)}
        disabled={busy}
        shakeNonce={shake}
        pulseNonce={pulse}
      />
      {cfg.enabled && streaming && (
        <p className="text-xs text-statusWarn" role="status">
          {t("streaming.now").replace("{name}", () => streaming)}
        </p>
      )}
      <StreamingFields state={state} />
    </Card>
  );
}
