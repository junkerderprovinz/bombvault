// A button for an action that cannot be undone asks by itself: the first press
// turns its words into the question, such as "Really delete?", and the second
// one does it. Nobody types a name to confirm.

export interface ConfirmButtonText {
  delete: string;
  remove: string;
  overwrite: string;
  wipe: string;
  /** What a screen reader hears after the question while the button is armed. */
  armed: string;
}

/** The verbs a confirm button asks about. */
export type ConfirmVerb = "delete" | "remove" | "overwrite" | "wipe";

/** How long an armed button waits for the second press, in ms. */
export const CONFIRM_ARMED_MS = 4000;

/** How a confirm button asks: the verb of its question, or a question of the caller's own. */
export interface ConfirmAsk {
  verb?: ConfirmVerb;
  question?: string;
}

/** What a press does: it arms a resting button and fires an armed one. */
export function confirmPress(armed: boolean): { armed: boolean; fire: boolean } {
  return armed ? { armed: false, fire: true } : { armed: true, fire: false };
}

/** The words of an armed button: the caller's own question, or the one for its verb. */
export function confirmLabel(text: ConfirmButtonText, verb: ConfirmVerb = "delete", question?: string): string {
  return question ?? text[verb];
}

/**
 * Disarms a confirm button when its time runs out, Escape is pressed on it,
 * or focus or a press goes elsewhere, and returns what stops the watch.
 * Escape goes no further, so a window around the button stays open.
 */
export function watchArmed(root: HTMLElement, disarm: () => void, ms = CONFIRM_ARMED_MS): () => void {
  const doc = root.ownerDocument;
  const timer = setTimeout(disarm, ms);
  const onKey = (e: Event) => {
    if ((e as KeyboardEvent).key !== "Escape") return;
    e.stopPropagation();
    disarm();
  };
  const onBlur = (e: Event) => {
    if (!root.contains((e as FocusEvent).relatedTarget as Node | null)) disarm();
  };
  const onPress = (e: Event) => {
    if (!root.contains(e.target as Node | null)) disarm();
  };
  root.addEventListener("keydown", onKey);
  root.addEventListener("focusout", onBlur);
  doc.addEventListener("pointerdown", onPress, true);
  return () => {
    clearTimeout(timer);
    root.removeEventListener("keydown", onKey);
    root.removeEventListener("focusout", onBlur);
    doc.removeEventListener("pointerdown", onPress, true);
  };
}
