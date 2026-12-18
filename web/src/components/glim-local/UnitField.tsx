// Stands in for GlimStone's UnitField until the package ships it.
import { useId } from "react";
import { NumberField } from "../NumberField";

const FIELD = "w-full rounded-control bg-stone-surface2 px-3 py-1.5 text-sm text-stone-text glim-field-focus glim-rate-input";

/**
 * A whole number with its unit inside the box. Without a unit the box keeps the
 * same width, so the fields of a card line up on the right.
 */
export function UnitField({
  value,
  onChange,
  min,
  max,
  label,
  unit,
  id,
  disabled,
}: {
  value: number;
  onChange: (next: number) => void;
  min?: number;
  max?: number;
  label: string;
  unit?: string;
  id?: string;
  disabled?: boolean;
}) {
  const unitId = useId();
  return (
    <span className="glim-rate">
      <NumberField
        id={id}
        value={value}
        min={min}
        max={max}
        disabled={disabled}
        aria-label={label}
        aria-describedby={unit ? unitId : undefined}
        wrapperClassName="w-full"
        className={FIELD}
        onChange={(e) => {
          const next = parseInt(e.currentTarget.value, 10);
          // An empty box is a number still being typed.
          if (Number.isFinite(next)) onChange(next);
        }}
      />
      {unit && (
        <span id={unitId} className="glim-rate-unit">
          {unit}
        </span>
      )}
    </span>
  );
}
