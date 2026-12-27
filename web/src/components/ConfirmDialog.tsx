// ConfirmDialog is the app's styled replacement for window.confirm(): a modal
// card with a header, a scrolling message and a Cancel/Confirm footer. The
// backdrop and Cancel both call onCancel. The header carries no close button,
// because the footer already answers and two ways to cancel read as a choice
// between two answers.
//
// It is a pure component, so tests can call it without a DOM. The stateful
// half (request queue, promise, portal, Escape, focus trap and focus return)
// lives in lib/useConfirm.tsx, which has to handle keys even after focus has
// left the dialog.
import type { ReactNode, Ref } from "react";
import { watchButtonRowFit } from "@glimstone/core";
import { Badge } from "./Badge";
import type { ConfirmAsk } from "../lib/confirmButton";
import { splitLead } from "../lib/splitLead";
import { Button, type ButtonTone } from "./Button";
import { ConfirmButton } from "./ConfirmButton";
import { IconClose } from "./navGlyphs";
import { WindowLead } from "./WindowLead";

export interface ConfirmDialogProps {
  /** A generic title such as t("confirmDialog.title"); the question itself
   *  goes in `message`. */
  title: string;
  message: string;
  /** What is about to happen, drawn on a band. The question of the message
   *  then leads under it in place of the title, and what follows the question
   *  is the quieter line. */
  picture?: ReactNode;
  /** With a picture: the quieter line, in place of what follows the question. */
  sub?: string;
  /** With a picture: the explanation in the (i) beside the question. */
  hint?: string;
  /** With a picture: an option that goes with the answer, such as "Don't ask
   *  again", as a checkbox at the start of the foot. */
  start?: ReactNode;
  confirmLabel: string;
  /** Translation key behind `confirmLabel`, so the confirm button can pick
   *  a glyph. A composed or data label has none. */
  confirmLabelKey?: string;
  cancelLabel: string;
  /** Glyph for a confirm label that has no translation key to pick one
   *  from. Wins over `confirmLabelKey`. */
  confirmGlyph?: ReactNode;
  /** A slot under the message for a control the action needs an answer to,
   *  such as a switch for "also remove X". Keep it to a switch or two. */
  extra?: ReactNode;
  /** Why the action cannot go ahead. Set, it disables Confirm and becomes
   *  the (i) in the button. */
  confirmBlocked?: string;
  /** Keeps the confirm button locked while the question still wants an answer. */
  confirmDisabled?: boolean;
  /** Makes Confirm a button that asks once more before it answers, for an
   *  action that cannot be undone. */
  confirmAsk?: ConfirmAsk;
  /** Surfaces of the two buttons, for a view that keeps one accent action. */
  confirmTone?: ButtonTone;
  cancelTone?: ButtonTone;
  onConfirm: () => void;
  onCancel: () => void;
  /** The dialog card's root DOM node, for useConfirm.tsx's focus trap. */
  ref?: Ref<HTMLDivElement>;
}
export function ConfirmDialog({
  title,
  message,
  picture,
  sub,
  hint,
  start,
  confirmLabel,
  confirmLabelKey,
  cancelLabel,
  confirmGlyph,
  confirmAsk,
  extra,
  confirmBlocked,
  confirmDisabled,
  confirmTone = "accent",
  cancelTone = "accent",
  onConfirm,
  onCancel,
  ref,
}: ConfirmDialogProps) {
  const { question, detail } = splitLead(message);
  const line = sub ?? detail;
  const answers = (
    <>
      <Button
        label={cancelLabel}
        labelKey="common.cancel"
        glyph={<IconClose />}
        tone={cancelTone}
        autoFocus
        onClick={onCancel}
      />
      {/* Confirm looks like Cancel. The question states the stakes, and a
          red button on every delete teaches people to read past it. */}
      {confirmAsk ? (
        <ConfirmButton
          label={confirmLabel}
          labelKey={confirmLabelKey ?? null}
          tone="accent"
          glyph={confirmGlyph}
          verb={confirmAsk.verb}
          question={confirmAsk.question}
          disabled={confirmDisabled || confirmBlocked !== undefined}
          onConfirm={onConfirm}
          hint={confirmBlocked}
        />
      ) : (
        <Button
          label={confirmLabel}
          // The meaning changes with the action confirmed (delete, prune,
          // overwrite), so there is no fixed key.
          labelKey={confirmLabelKey ?? null}
          glyph={confirmGlyph}
          tone={confirmTone}
          disabled={confirmDisabled || confirmBlocked !== undefined}
          onClick={onConfirm}
          hint={confirmBlocked}
        />
      )}
    </>
  );
  return (
    <div
      className="glim-modal-backdrop fixed inset-0 z-50 flex items-center justify-center p-4"
      onClick={(e) => {
        if (e.target === e.currentTarget) onCancel();
      }}
    >
      <div
        ref={ref}
        role="dialog"
        aria-modal="true"
        aria-labelledby="confirmdialog-title"
        aria-describedby={picture && !line ? undefined : "confirmdialog-message"}
        className={
          picture
            ? "glim-modal-card glim-window glim-window--picture"
            : "glim-modal-card relative flex max-h-[85vh] w-full max-w-md flex-col rounded-card bg-overlay shadow-(--elevation-modal)"
        }
      >
        {picture ? (
          <>
            <WindowLead id="confirmdialog-title" subId="confirmdialog-message" picture={picture} title={question} sub={line} hint={hint} />
            {extra !== undefined && <div className="glim-modal-body glim-window-body">{extra}</div>}
            <div className="glim-modal-foot">
              {start !== undefined && <div className="glim-window-start">{start}</div>}
              <div ref={watchButtonRowFit} data-dialog-actions className="glim-window-actions">
                {answers}
              </div>
            </div>
          </>
        ) : (
          <>
            <div className="flex items-start px-5 py-4">
              {/* The heading Badge overlaps the card's top edge. It is positioned
                  against the outer card, which has no overflow of its own, so it
                  is not clipped; see Badge.tsx. */}
              <h2 id="confirmdialog-title" className="flex items-center">
                <Badge tone="heading" size="heading" wrap>{title}</Badge>
              </h2>
            </div>

            {/* The message is also the dialog's accessible description, so the
                stakes are announced, not just shown. */}
            <div className="min-h-0 flex-1 overflow-y-auto px-5 py-4">
              <p id="confirmdialog-message" className="text-sm leading-relaxed text-stone-textSub wrap-break-word">
                {message}
              </p>
              {/* Outside the described paragraph, so a switch is reached as a
                  control rather than read out as prose. */}
              {extra !== undefined && <div className="mt-4">{extra}</div>}
            </div>

            <div ref={watchButtonRowFit} data-dialog-actions className="glim-button-row gap-3 px-5 py-4">
              {answers}
            </div>
          </>
        )}
      </div>
    </div>
  );
}
