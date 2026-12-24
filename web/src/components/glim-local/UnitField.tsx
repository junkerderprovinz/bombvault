import { useId } from "react";
import { NumberField as GlimNumberField } from "@glimstone/react/NumberField";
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
    <span className="glim-unit">
      <NumberField
        {...rest}
        aria-describedby={[describedBy, unit && unitId].filter(Boolean).join(" ") || undefined}
        wrapperClassName="w-full"
        className={`${className} w-full glim-unit-input`}
      />
      {unit && (
        <span id={unitId} className="glim-unit-name">
          {unit}
        </span>
      )}
    </span>
  );
}

/** A whole number with its unit, for a value that is kept as a number. It is as
 *  wide as a RateField, with or without a unit, so a card's fields line up. */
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
  return (
    <GlimNumberField
      id={id}
      value={value}
      min={min}
      max={max}
      disabled={disabled}
      aria-label={label}
      unit={unit}
      className="w-36 pointer-coarse:w-46"
      onChange={(e) => {
        const next = parseInt(e.currentTarget.value, 10);
        // An empty box is a number still being typed.
        if (Number.isFinite(next)) onChange(next);
      }}
    />
  );
}
