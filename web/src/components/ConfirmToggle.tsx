import { useEffect, useRef, useState } from "react";
import { confirmPress, watchArmed } from "@glimstone/core";
import { useT } from "../lib/i18n";
import { Toggle } from "./Toggle";

// A switch whose way off cannot simply be switched back, such as a role the
// other instance has to allow again. Switching it on goes through at once.
// Switching it off asks first: the question stands beside the switch and the
// second press does it, and it falls back by itself as ConfirmButton does.

export function ConfirmToggle({
  checked,
  onChange,
  label,
  question,
  warning,
  disabled,
  className,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  /** The switch's accessible name. Callers print it next to the switch. */
  label: string;
  /** What the switch asks before it goes off, such as "Really switch off?". */
  question: string;
  /** One sentence on what cannot be undone, shown under the switch while it asks. */
  warning?: string;
  disabled?: boolean;
  /** Passed to the switch, for a shake that replays a failed save. */
  className?: string;
}) {
  const { t } = useT();
  const [armed, setArmed] = useState(false);
  const root = useRef<HTMLSpanElement>(null);

  useEffect(() => {
    if (!armed || !root.current) return;
    return watchArmed(root.current, () => setArmed(false));
  }, [armed]);
  useEffect(() => {
    if (disabled || !checked) setArmed(false);
  }, [disabled, checked]);

  function change(next: boolean) {
    if (next) {
      onChange(true);
      return;
    }
    const press = confirmPress(armed);
    setArmed(press.armed);
    if (press.fire) onChange(false);
  }

  return (
    <span ref={root} className="relative inline-flex items-center gap-2">
      {armed && (
        <span className="text-xs font-semibold text-statusFail" aria-hidden="true">
          {question}
        </span>
      )}
      <Toggle checked={checked} label={label} hideLabel disabled={disabled} onChange={change} className={className} />
      {armed && warning && (
        <span className="glim-confirm-warning" aria-hidden="true">
          {warning}
        </span>
      )}
      <span role="status" className="glim-sr-only">
        {armed ? [question, warning, t("confirmButton.armed")].filter(Boolean).join(" ") : ""}
      </span>
    </span>
  );
}
