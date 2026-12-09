import { useRef, type KeyboardEvent, type ReactNode } from "react";
import {
  accentChecked,
  accentChoices,
  accentName,
  accentOwn,
  hueChoiceStep,
  toneChecked,
  toneChoices,
  toneName,
  toneOwn,
  type AccentChoiceText,
  type ToneChoiceText,
} from "@glimstone/core";
import { contrastOn, DEFAULT_ACCENT, SYSTEM_ACCENT } from "../lib/accent";
import { ColorPickerSwatch } from "./ColorPickerPopover";
import { IconAccentSystem } from "./glyphs";

// GlimStone's AccentChoice and ToneChoice: a row of discs that behaves as one
// radio group, and a swatch of one's own after it that opens the colour
// picker. The presets are fixed examples, so Sunflower is the way back.

interface Disc {
  value: string;
  name: string;
  className: string;
  face: ReactNode;
}

function DiscRow({
  label,
  discs,
  checked,
  own,
  ownName,
  ownHint,
  start,
  disabled,
  onChange,
}: {
  label: string;
  discs: Disc[];
  checked: number;
  own: string | undefined;
  ownName: string;
  ownHint: string;
  /** The colour the picker opens on. */
  start: string;
  disabled?: boolean;
  onChange: (value: string) => void;
}) {
  const row = useRef<HTMLDivElement>(null);

  function step(e: KeyboardEvent<HTMLButtonElement>, at: number) {
    const rtl = getComputedStyle(e.currentTarget).direction === "rtl";
    const next = hueChoiceStep(e.key, at, discs.length, rtl);
    if (next === undefined) return;
    e.preventDefault();
    onChange(discs[next]!.value);
    row.current?.querySelectorAll<HTMLButtonElement>('[role="radio"]')[next]?.focus();
  }

  return (
    <div className="glim-hue-choice">
      <div ref={row} role="radiogroup" aria-label={label} className="contents">
        {discs.map((disc, at) => (
          <button
            key={disc.value || "follow"}
            type="button"
            role="radio"
            aria-checked={at === checked}
            aria-label={disc.name}
            title={disc.name}
            tabIndex={at === Math.max(checked, 0) ? 0 : -1}
            disabled={disabled}
            className={disc.className}
            onClick={() => onChange(disc.value)}
            onKeyDown={(e) => step(e, at)}
          >
            {disc.face}
          </button>
        ))}
      </div>
      <ColorPickerSwatch
        value={start}
        onChange={onChange}
        label={ownName}
        title={own ? ownName : ownHint}
        pressed={!!own}
        disabled={disabled}
        className="glim-hue-disc glim-hue-disc--own"
      >
        <span style={own ? { background: own } : undefined} />
      </ColorPickerSwatch>
    </div>
  );
}

/** AccentChoice is the accent row: the device's colour where it gives one, the
 *  eight presets and a colour of one's own. `value` is a hex or "system". */
export function AccentChoice({
  label,
  text,
  value,
  system,
  disabled,
  onChange,
}: {
  label: string;
  text: AccentChoiceText;
  value: string;
  /** The device's colour for the theme on screen, if it gives one. */
  system: string | undefined;
  disabled?: boolean;
  onChange: (value: string) => void;
}) {
  const own = accentOwn(value);
  const discs = accentChoices(system).map((choice) =>
    choice === SYSTEM_ACCENT
      ? {
          value: choice,
          name: accentName(choice, text),
          className: "glim-hue-disc glim-accent-system",
          face: (
            <span style={{ background: system, color: contrastOn(system!) }}>
              <IconAccentSystem />
            </span>
          ),
        }
      : { value: choice, name: accentName(choice, text), className: "glim-hue-disc", face: <span style={{ background: choice }} /> }
  );
  return (
    <DiscRow
      label={label}
      discs={discs}
      checked={accentChecked(value, system)}
      own={own}
      ownName={own ? accentName(own, text) : text.own}
      ownHint={text.ownHint}
      start={own ?? (value === SYSTEM_ACCENT ? (system ?? DEFAULT_ACCENT) : value)}
      disabled={disabled}
      onChange={onChange}
    />
  );
}

/** ToneChoice is the ground tone row: the accent as a ring, which the stone
 *  follows until told otherwise, the eight presets and a colour of one's own. */
export function ToneChoice({
  label,
  text,
  value,
  onChange,
}: {
  label: string;
  text: ToneChoiceText;
  value: string | undefined;
  onChange: (value: string | undefined) => void;
}) {
  const own = toneOwn(value);
  const discs = toneChoices().map((choice) => ({
    value: choice,
    name: toneName(choice, text),
    className: choice ? "glim-hue-disc" : "glim-hue-disc glim-tone-follow",
    face: <span style={choice ? { background: choice } : undefined} />,
  }));
  return (
    <DiscRow
      label={label}
      discs={discs}
      checked={toneChecked(value)}
      own={own}
      ownName={own ? toneName(own, text) : text.own}
      ownHint={text.ownHint}
      start={value || DEFAULT_ACCENT}
      onChange={(next) => onChange(next || undefined)}
    />
  );
}
