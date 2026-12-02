// A folder set's size limit is stored in bytes and set in MB or GB, the binary
// units restic and the rest of the interface count in.

import { formatNumber } from "./numberFormat";

export type SizeUnit = "MB" | "GB";

export const SIZE_UNITS: SizeUnit[] = ["MB", "GB"];

const UNIT_BYTES: Record<SizeUnit, number> = { MB: 1024 ** 2, GB: 1024 ** 3 };

export interface SizeLimit {
  /** What the number field holds, "" for no limit. */
  value: string;
  unit: SizeUnit;
}

/** sizeLimitParts splits a limit for the row: GB when it is a whole number of
 *  them, MB otherwise, and an empty field for none. */
export function sizeLimitParts(bytes: number | undefined): SizeLimit {
  if (!bytes) return { value: "", unit: "MB" };
  const unit: SizeUnit = bytes % UNIT_BYTES.GB === 0 ? "GB" : "MB";
  return { value: String(bytes / UNIT_BYTES[unit]), unit };
}

/** sizeLimitBytes reads the row back. An empty field or a number that is not
 *  above zero is no limit. */
export function sizeLimitBytes({ value, unit }: SizeLimit): number {
  const n = Number(value);
  return n > 0 ? Math.round(n * UNIT_BYTES[unit]) : 0;
}

/** sizeLimitText writes a limit for a sentence, such as 300 MB. */
export function sizeLimitText(bytes: number): string {
  const { value, unit } = sizeLimitParts(bytes);
  return `${formatNumber(Number(value))} ${unit}`;
}
