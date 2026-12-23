// Stands in for GlimStone's UnitField until the package ships it.
import { useId } from "react";
import { NumberField, type NumberFieldProps } from "../NumberField";

/**
 * A NumberField with its unit inside the box. Without a unit the box keeps the
 * same width, so the fields of a card line up on the right.
 */
export function UnitInput({
  unit,
  className = "",
  "aria-describedby": describedBy,
  ...rest
}: Omit<NumberFieldProps, "wrapperClassName"> & { unit?: string }) {
  const unitId = useId();
  return (
    <span className="glim-rate">
      <NumberField
        {...rest}
        aria-describedby={[describedBy, unit && unitId].filter(Boolean).join(" ") || undefined}
        wrapperClassName="w-full"
        className={`${className} w-full glim-rate-input`}
      />
      {unit && (
        <span id={unitId} className="glim-rate-unit">
          {unit}
        </span>
      )}
    </span>
  );
}

const FIELD = "rounded-control px-3 py-1.5 text-sm text-stone-text disabled:bg-off disabled:text-off";

/** A whole number with its unit, for a value that is kept as a number. */
export function UnitField({
  value,
  onChange,
  min,
  max,
  label,
  unit,
  id,
  disabled,
  well = false,
}: {
  value: number;
  onChange: (next: number) => void;
  min?: number;
  max?: number;
  label: string;
  unit?: string;
  id?: string;
  disabled?: boolean;
  /** Set where the field stands on a lighter surface than the card. */
  well?: boolean;
}) {
  return (
    <UnitInput
      id={id}
      value={value}
      min={min}
      max={max}
      disabled={disabled}
      aria-label={label}
      unit={unit}
      className={`${FIELD} ${well ? "bg-stone-surface3 glim-field-focus-well" : "bg-stone-surface2 glim-field-focus"}`}
      onChange={(e) => {
        const next = parseInt(e.currentTarget.value, 10);
        // An empty box is a number still being typed.
        if (Number.isFinite(next)) onChange(next);
      }}
    />
  );
}
