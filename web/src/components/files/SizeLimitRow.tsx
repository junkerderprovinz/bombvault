import { useId } from "react";
import { useT } from "../../lib/i18n";
import { SIZE_UNITS, type SizeLimit, type SizeUnit } from "../../lib/sizeLimit";
import { NumberField } from "../NumberField";
import { Selector } from "../Selector";
import { SettingRow } from "../storage/rows";

/** SizeLimitRow sets the size above which a folder set leaves files out. */
export function SizeLimitRow({ value, onChange }: { value: SizeLimit; onChange: (next: SizeLimit) => void }) {
  const { t } = useT();
  const id = useId();
  return (
    <SettingRow label={t("files.maxFileSize")} hint={t("files.maxFileSizeHint")} htmlFor={id} newId="files-size-limit">
      <NumberField
        id={id}
        wrapperClassName="w-28"
        min={0}
        value={value.value}
        onChange={(e) => onChange({ ...value, value: e.target.value })}
        className="w-full rounded-control bg-stone-surface2 px-3 py-1.5 text-sm text-stone-text glim-field-focus"
      />
      <Selector
        label={t("files.maxFileSize")}
        items={SIZE_UNITS.map((unit) => ({ id: unit, label: unit }))}
        active={value.unit}
        onChange={(unit) => onChange({ ...value, unit: unit as SizeUnit })}
        activation="manual"
        inline
      />
    </SettingRow>
  );
}
