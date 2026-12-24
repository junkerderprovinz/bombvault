import { useId } from "react";
import { componentText } from "@glimstone/core";
import { MultiSelect } from "@glimstone/react/MultiSelect";
import { useT } from "../../lib/i18n";
import { useStreaming, type StreamingNumberKey, type StreamingState } from "../../lib/useStreaming";
import { Card, ToggleRow } from "../../pages/settings/shared";
import { UnitInput } from "../glim-local/UnitField";
import { InfoBubble } from "../InfoBubble";
import type { NumberFieldProps } from "../NumberField";
import { RateField } from "../RateField";
import { SettingRow } from "./rows";

const NUMBER_FIELDS: { key: StreamingNumberKey; label: "streaming.threshold" | "streaming.limit" | "streaming.hold"; hint: "streaming.thresholdHint" | "streaming.limitHint" | "streaming.holdHint"; max: number; width: string }[] = [
  { key: "thresholdMbit", label: "streaming.threshold", hint: "streaming.thresholdHint", max: 10000, width: "not-pointer-coarse:[&_.glim-rate]:w-32!" },
  { key: "limitKiB", label: "streaming.limit", hint: "streaming.limitHint", max: 10000000, width: "not-pointer-coarse:[&_.glim-rate]:w-40!" },
  { key: "holdMin", label: "streaming.hold", hint: "streaming.holdHint", max: 120, width: "not-pointer-coarse:[&_.glim-rate]:w-32!" },
];

/** StreamingFields are the media servers and the three numbers that say when
 *  a stream counts and how far a copy slows down for it. They rest while the
 *  throttle is off. */
function StreamingFields({ state }: { state: StreamingState }) {
  const { t, lang } = useT();
  const { cfg, candidates, setNumber, setServers } = state;
  const id = useId();
  if (!cfg) return null;

  const off = !cfg.enabled;
  const gone = cfg.mediaServers.filter((name) => !candidates.some((c) => c.name === name));
  const options = [
    ...candidates.map((c) => ({ value: c.name, label: c.hostNetwork ? `${c.name} (${t("streaming.hostNetwork")})` : c.name })),
    ...gone.map((name) => ({ value: name, label: `${name} (${t("containers.notInstalled")})` })),
  ];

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

      <div className="flex flex-wrap gap-2">
        {NUMBER_FIELDS.map(({ key, label, hint, max, width }) => {
          const field: NumberFieldProps = {
            id: `${id}-${key}`,
            min: 1,
            max,
            disabled: off,
            value: cfg[key],
            onChange: (e) => setNumber(key, Math.min(max, Math.max(1, parseInt(e.target.value, 10) || 1))),
            className: "rounded-control bg-stone-surface3 text-stone-text text-sm px-3 py-1.5 glim-field-focus-well disabled:bg-off disabled:text-off",
          };
          return (
            <div
              key={key}
              data-search-row={t(label)}
              className="flex min-w-fit max-w-full flex-1 flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-(--radius-nested) bg-stone-surface2 px-3 py-2 max-md:basis-full"
            >
              <span className="flex items-center gap-1.5 text-sm text-stone-text">
                <label htmlFor={field.id}>{t(label)}</label>
                <InfoBubble tip={t(hint)} />
              </span>
              <span className={`ms-auto flex flex-wrap items-center justify-end gap-2 ${width}`}>
                {key === "limitKiB" ? <RateField {...field} /> : <UnitInput {...field} unit={key === "holdMin" ? t("unitFields.unitMin") : "Mbit/s"} />}
              </span>
            </div>
          );
        })}
      </div>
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
