import { useEffect, useRef, useState, type ReactNode } from "react";
import { confirmLabel, confirmPress, watchArmed, type ConfirmButtonText, type ConfirmVerb } from "@glimstone/core";
import { useT } from "../lib/i18n";
import { Button, type ButtonTone } from "./Button";

// A button for an action that cannot be undone. It rests in the accent unless
// its place asks for a quieter tone, and the first press turns its words into
// the question in the danger hue, the second press does it. It falls back by
// itself after a few seconds, on Escape, and when focus or a press goes
// elsewhere, so a stray click never deletes anything. It rests at the width of
// its own word and grows to the question only when it asks.

export function ConfirmButton({
  label,
  labelKey,
  verb = "delete",
  question,
  onConfirm,
  glyph,
  tone = "accent",
  glyphOnly,
  disabled,
  busy,
  className,
  hint,
}: {
  /** The verb at rest, such as "Delete". */
  label: string;
  /** The translation key behind `label`, which picks the glyph; see Button. */
  labelKey: string | null;
  /** Which question the armed button asks. */
  verb?: ConfirmVerb;
  /** A question of the caller's own, in place of the verb's. */
  question?: string;
  /** Called on the second press. */
  onConfirm: () => void;
  glyph?: ReactNode;
  /** The surface at rest, quiet in a row of quiet buttons. */
  tone?: ButtonTone;
  /** Rests as its glyph alone, for a row with no room for words. */
  glyphOnly?: boolean;
  disabled?: boolean;
  busy?: boolean;
  className?: string;
  hint?: string;
}) {
  const { t } = useT();
  const [armed, setArmed] = useState(false);
  const root = useRef<HTMLSpanElement>(null);
  const text: ConfirmButtonText = {
    delete: t("confirmButton.delete"),
    remove: t("confirmButton.remove"),
    overwrite: t("confirmButton.overwrite"),
    wipe: t("confirmButton.wipe"),
    armed: t("confirmButton.armed"),
  };
  const asked = confirmLabel(text, verb, question);

  useEffect(() => {
    if (!armed || !root.current) return;
    return watchArmed(root.current, () => setArmed(false));
  }, [armed]);
  useEffect(() => {
    if (disabled) setArmed(false);
  }, [disabled]);

  function press() {
    const next = confirmPress(armed);
    setArmed(next.armed);
    if (next.fire) onConfirm();
  }

  return (
    <span ref={root} className="glim-confirm-button-wrap">
      <Button
        label={armed ? asked : label}
        labelKey={labelKey}
        glyph={glyph}
        tone={armed ? "accent" : tone}
        glyphOnly={glyphOnly}
        disabled={disabled}
        busy={busy}
        keepLabel={armed}
        hint={hint}
        onClick={press}
        className={["glim-confirm-button", armed && "glim-confirm-button--armed", className].filter(Boolean).join(" ")}
      />
      <span role="status" className="glim-sr-only">
        {armed ? `${asked} ${text.armed}` : ""}
      </span>
    </span>
  );
}
