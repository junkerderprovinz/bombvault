import { useEffect, useRef, useState, type ReactNode } from "react";
import { confirmLabel, confirmPress, watchArmed, type ConfirmButtonText, type ConfirmVerb } from "@glimstone/core";
import { useT } from "../lib/i18n";
import { Button, type ButtonTone, type ButtonVariant } from "./Button";

// A button for an action that cannot be undone. It rests like the buttons
// around it, and the first press turns its words into the question in the
// danger hue, the second press does it. It falls back by itself after a few
// seconds, on Escape, and when focus or a press goes elsewhere, so a stray
// click never deletes anything. It rests at the width of its own word and
// grows to the question only when it asks. What the question cannot hold, such
// as the backups that go with a location, stands as one sentence under it
// while it asks.

export function ConfirmButton({
  label,
  labelKey,
  verb = "delete",
  question,
  onConfirm,
  glyph,
  tone = "neutral",
  glyphOnly,
  disabled,
  busy,
  className,
  hint,
  warning,
  variant,
  title,
  hueIndex,
  onArmedChange,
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
  /** How it looks at rest, "accent" only for the main button of a window or page. */
  tone?: ButtonTone;
  /** Rests as its glyph alone, for a row with no room for words. */
  glyphOnly?: boolean;
  disabled?: boolean;
  busy?: boolean;
  className?: string;
  hint?: string;
  /** One sentence on what cannot be undone, shown under the button while it asks. */
  warning?: string;
  variant?: ButtonVariant;
  title?: string;
  hueIndex?: number;
  /** Told when the button starts or stops asking, for a caller that fetches
   *  what the warning says only once it is needed. */
  onArmedChange?: (armed: boolean) => void;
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
  const armedChanged = useRef(onArmedChange);
  armedChanged.current = onArmedChange;

  useEffect(() => {
    if (!armed || !root.current) return;
    return watchArmed(root.current, () => setArmed(false));
  }, [armed]);
  useEffect(() => {
    if (disabled) setArmed(false);
  }, [disabled]);
  useEffect(() => {
    armedChanged.current?.(armed);
  }, [armed]);

  function press() {
    const button = root.current?.querySelector<HTMLElement>(".glim-btn");
    if (!armed && button) {
      const { width, height } = getComputedStyle(button);
      button.style.setProperty("--confirm-rest-w", width);
      button.style.setProperty("--confirm-rest-h", height);
    }
    const next = confirmPress(armed);
    setArmed(next.armed);
    if (next.fire) onConfirm();
  }

  return (
    <span ref={root} className={["glim-confirm-button-wrap", warning && "glim-confirm-button-wrap--warns"].filter(Boolean).join(" ")}>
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
        variant={variant}
        title={title}
        hueIndex={hueIndex}
        onClick={press}
        className={["glim-confirm-button", armed && "glim-confirm-button--armed", className].filter(Boolean).join(" ")}
      />
      {armed && warning && (
        <span className="glim-confirm-warning" aria-hidden="true">
          {warning}
        </span>
      )}
      <span role="status" className="glim-sr-only">
        {armed ? [asked, warning, text.armed].filter(Boolean).join(" ") : ""}
      </span>
    </span>
  );
}
