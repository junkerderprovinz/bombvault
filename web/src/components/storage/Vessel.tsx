import type { StorageLocationCapacity } from "../../lib/api";
import { FORECAST_CAP_WEEKS } from "../../lib/forecast";
import { useT } from "../../lib/i18n";
import { amountText, fillOf, type Fill } from "../../lib/storageLocations";
import { useTipBubble } from "../../lib/useTipBubble";
import { Bucket } from "./Bucket";

type T = ReturnType<typeof useT>["t"];

/** When a location is full at its growth, as a few words. */
export function forecastText(t: T, weeks: number | undefined): string {
  if (weeks === undefined) return "";
  if (weeks > FORECAST_CAP_WEEKS) return t("storage.vessel.fullOverYear");
  return t("storage.vessel.fullInWeeks", weeks);
}

/** How full a location is and when it fills, as one sentence. */
export function fillTip(t: T, fill: Fill): string {
  if (fill.state === "unsupported") return t("storage.vessel.unsupportedTip");
  if (fill.state === "unmeasured") return t("storage.vessel.unmeasuredTip");
  const pct = String(Math.round(fill.share * 100));
  const forecast = forecastText(t, fill.weeks);
  return forecast
    ? t("storage.vessel.usedForecast").replace("{pct}", pct).replace("{full}", forecast)
    : t("storage.vessel.used").replace("{pct}", pct);
}

/**
 * Vessel shows how full a storage location is: a bucket filled to the used
 * share, with when it fills and how much it holds beside it.
 */
export function Vessel({
  capacity,
  forecast = true,
}: {
  capacity: StorageLocationCapacity;
  /** Whether the line above the amount says when the location is full. Off
   *  where the forecast stands beside the vessel already. */
  forecast?: boolean;
}) {
  const { t } = useT();
  const fill = fillOf(capacity);
  const measured = fill.state === "measured";
  const tip = fillTip(t, fill);
  const bubble = useTipBubble(tip);
  const warn = measured && fill.warn;
  const top = measured
    ? (forecast && forecastText(t, fill.weeks)) || t("storage.vessel.full")
    : t("storage.vessel.unknown");
  const amount = amountText(t, capacity);

  return (
    <>
      <span
        ref={bubble.ref}
        tabIndex={0}
        aria-label={tip}
        aria-describedby={bubble.describedBy}
        {...bubble.handlers}
        className="glim-pic inline-flex min-w-0 max-w-full items-stretch gap-2 rounded-control text-stone-textSub"
      >
        <Bucket share={measured ? fill.share : undefined} warn={warn} className="flex-none" />
        <span className="flex min-w-0 flex-col justify-between text-start text-xs leading-4 md:min-w-[10.5rem]">
          <span className={warn && forecast ? "text-statusWarn" : "text-stone-textMuted"}>{top}</span>
          <span className="text-sm tabular-nums text-stone-textSub">{amount}</span>
        </span>
      </span>
      {bubble.bubble}
    </>
  );
}
