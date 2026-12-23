// A number field for a rate in KiB/s with the same rate in MB/s and Mbit/s in
// front of it, because providers quote bandwidth in bits. The two are siblings
// so the row's control box lines them up and wraps them like its other
// children.
import { useId } from "react";
import { rateHint } from "../lib/rate";
import { UnitInput } from "./glim-local/UnitField";
import type { NumberFieldProps } from "./NumberField";

/** The same rate in MB/s and Mbit/s, in front of a field that takes KiB/s. */
export function RateHint({ kib, id }: { kib: number; id?: string }) {
  const hint = rateHint(kib);
  if (!hint) return null;
  return (
    <span id={id} className="whitespace-nowrap text-xs tabular-nums text-stone-textMuted">
      {hint}
    </span>
  );
}

export function RateField(props: Omit<NumberFieldProps, "wrapperClassName">) {
  const hintId = useId();
  const hint = rateHint(Number(props.value));
  return (
    <>
      <RateHint kib={Number(props.value)} id={hintId} />
      <UnitInput {...props} unit="KiB/s" aria-describedby={hint ? hintId : undefined} />
    </>
  );
}
