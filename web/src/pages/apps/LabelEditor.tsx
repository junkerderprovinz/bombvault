import { useState } from "react";
import { Button } from "../../components/Button";
import { useT } from "../../lib/i18n";

const MAX_LENGTH = 40;

/** LabelEditor shows the labels of an app as chips and takes a new one on
 *  Enter. A label is the same label in any case. */
export function LabelEditor({ value, onChange }: { value: string[]; onChange: (next: string[]) => void }) {
  const { t } = useT();
  const [draft, setDraft] = useState("");

  function add() {
    const label = draft.trim();
    if (label === "" || value.some((v) => v.toLowerCase() === label.toLowerCase())) return;
    setDraft("");
    onChange([...value, label]);
  }

  return (
    <div className="flex flex-wrap items-center gap-2">
      {value.map((label) => (
        <span key={label} className="inline-flex items-center gap-1 rounded-pill bg-accent text-accentContrast ps-2.5 pe-1 py-0.5 text-xs font-medium">
          {label}
          <Button
            label={t("android.labels.remove").replace("{label}", label)}
            labelKey="android.labels.remove"
            variant="chip"
            onClick={() => onChange(value.filter((v) => v !== label))}
          />
        </span>
      ))}
      <input
        value={draft}
        maxLength={MAX_LENGTH}
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            add();
          }
        }}
        onBlur={add}
        placeholder={t("android.labels.add")}
        aria-label={t("android.labels.add")}
        className="glim-input w-40"
      />
    </div>
  );
}
