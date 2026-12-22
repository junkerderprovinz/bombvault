import type { CSSProperties } from "react";
import { componentText } from "@glimstone/core";
import { TimePicker as GlimTimePicker } from "@glimstone/react";
import { hueVars } from "../lib/appearance";
import { useT } from "../lib/i18n";

/** A time of day as "HH:MM", settable to the minute. A half-typed time is
 *  kept in the field and not reported, since every schedule needs a whole one. */
export function TimePicker({
  value,
  onChange,
  label,
  hueIndex,
  disabled,
}: {
  value: string;
  onChange: (value: string) => void;
  label: string;
  /** Rainbow position, usually that of the card around it. */
  hueIndex?: number;
  disabled?: boolean;
}) {
  const { lang } = useT();
  const picker = (
    <GlimTimePicker
      label={label}
      value={value || null}
      onChange={(time) => time !== null && onChange(time)}
      disabled={disabled}
      text={componentText(lang).timePicker}
    />
  );
  if (hueIndex === undefined) return picker;
  return (
    <span className="glim-hue contents" style={hueVars(hueIndex) as CSSProperties}>
      {picker}
    </span>
  );
}
