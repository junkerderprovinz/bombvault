import { useTipBubble } from "../lib/useTipBubble";

// InfoBubble is a neutral (i) icon that shows a short help text on hover and
// focus, so an explanation sits beside its label instead of in a permanent
// paragraph under the control. It is never accent-coloured, because the accent
// means active.
//
// The icon sits inside a 27px box whose negative margin gives the strike area
// back to the layout, so a finger gets a comfortable target while the icon
// takes no more room between label words than its own ink. The inner span is
// GlimStone's mark, which takes its ink from the box around it.
//
// `onAccent` is for an icon that sits on a control's own surface, such as a
// heading badge on the accent fill or a button that HintSlot lays it over: it
// inherits that surface's ink and keeps full opacity.
export function InfoBubble({ tip, onAccent = false }: { tip: string; onAccent?: boolean }) {
  const tooltip = useTipBubble(tip, false, true);

  return (
    <>
      <span
        ref={tooltip.ref}
        role="img"
        aria-label={tip}
        aria-describedby={tooltip.describedBy}
        tabIndex={0}
        {...tooltip.handlers}
        // Inside a <label>, a click would also focus the label's input and
        // close the tooltip. The forwarding is native, so only preventDefault
        // stops it; focus still lands here because browsers assign it on
        // mousedown.
        onClick={(e) => e.preventDefault()}
        className={`inline-flex h-[27px] w-[27px] flex-none cursor-help items-center justify-center rounded-pill p-1.5 -m-1.5 focus-visible:outline-solid focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-(--focus-ring) ${
          onAccent ? "text-current" : "text-stone-textMuted opacity-80 hover:opacity-100 focus:opacity-100"
        }`}
      >
        <span className="glim-info-icon glim-info-icon--on-accent">
          <svg viewBox="0 0 16 16" width="15" height="15" fill="none" aria-hidden="true">
            <path className="glim-glyph-filled" fill="currentColor" fillRule="evenodd" d="M0 0h16v16H0ZM8 3.5a1 1 0 1 0 0 2a1 1 0 1 0 0-2ZM7.2 7.6a.8.8 0 0 1 1.6 0v3.4a.8.8 0 0 1-1.6 0Z" />
            <g className="glim-glyph-line">
              <circle cx="8" cy="4.6" r="0.9" fill="currentColor" />
              <path d="M8 7v4.4" stroke="currentColor" strokeWidth="1.3" strokeLinecap="round" />
            </g>
          </svg>
        </span>
      </span>
      {tooltip.bubble}
    </>
  );
}
