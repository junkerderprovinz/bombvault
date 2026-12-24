import { useId } from "react";
import { useT } from "../../lib/i18n";
import { sizeUnit } from "../../lib/numberFormat";
import { SIZE_UNITS, type SizeLimit } from "../../lib/sizeLimit";
import { NumberField } from "../NumberField";
import { SelectField } from "../SelectField";
import { SettingRow } from "../storage/rows";

/** SizeLimitRow sets the size above which a folder set leaves files out. */
export function SizeLimitRow({ value, onChange }: { value: SizeLimit; onChange: (next: SizeLimit) => void }) {
  const { t } = useT();
  const id = useId();
  return (
    <SettingRow label={t("files.maxFileSize")} hint={t("files.maxFileSizeHint")} htmlFor={id} newId="files-size-limit">
      <span className="glim-unit glim-unit-pick">
        <NumberField
          id={id}
          wrapperClassName="w-full"
          steppers={false}
          min={0}
          value={value.value}
          onChange={(e) => onChange({ ...value, value: e.target.value })}
          className="w-full rounded-control bg-stone-surface2 px-3 py-1.5 text-sm text-stone-text glim-field-focus glim-unit-input"
        />
        <span className="glim-unit-name">
          <SelectField
            label={t("files.maxFileSize")}
            options={SIZE_UNITS.map((unit) => ({ value: unit, label: sizeUnit(unit === "GB" ? "gigabyte" : "megabyte") }))}
            value={value.unit}
            onChange={(unit) => onChange({ ...value, unit })}
            className="rounded-control px-1.5 py-0.5"
          />
        </span>
      </span>
    </SettingRow>
  );
}
