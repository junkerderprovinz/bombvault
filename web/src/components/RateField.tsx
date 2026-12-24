import { componentText } from "@glimstone/core";
import { RateField as GlimRateField, type RateFieldProps } from "@glimstone/react/RateField";
import { useT } from "../lib/i18n";
import { useSpeedUnit } from "../lib/speedUnit";

/** A speed limit in the page's language and in the unit chosen under Appearance. */
export function RateField(props: Omit<RateFieldProps, "text" | "speed">) {
  const { lang } = useT();
  return <GlimRateField {...props} text={componentText(lang).rateField} speed={useSpeedUnit()} />;
}
