import { useLayoutEffect, useRef, type ReactNode } from "react";
import { useIsDesktop } from "../lib/useMediaQuery";
import { Button } from "./Button";
import { ConfirmButton } from "./ConfirmButton";

/** What the corner reports to index.css, so toasts rise above it. */
const CLEARANCE = "--page-actions-clearance";

/**
 * PageActions holds what a page is there for, in the same corner on every
 * page: the bottom end of the content column, floating over the rows that
 * scroll under it.
 *
 * It is the last child of the page's root element and sticks to the bottom of
 * the scroller, so it is never fixed and needs no width or offset of its own.
 * At the end of the page it takes its place in the flow below the last row and
 * covers nothing. index.css lets the page's root fill the scroller, which
 * keeps the corner at the bottom of a page shorter than the window.
 *
 * A phone's column has no room beside the buttons, so a row passing under
 * them would show in pieces around them. There the corner stands on a band of
 * the page's colour, as StickyActionBar does, no taller than the scroll padding
 * Layout keeps for such a bar.
 */
export function PageActions({ children }: { children: ReactNode }) {
  const bar = useRef<HTMLDivElement>(null);

  // How far the corner reaches up from the bottom of the window depends on
  // what stands below the scroller and on how many rows the actions wrap
  // into, so it is measured.
  useLayoutEffect(() => {
    const el = bar.current;
    if (!el) return;
    const root = document.documentElement;
    const report = () => {
      const scroller = el.closest("main");
      const below = scroller ? window.innerHeight - scroller.getBoundingClientRect().bottom : 0;
      root.style.setProperty(CLEARANCE, `${Math.max(0, below) + el.offsetHeight}px`);
    };
    const observer = new ResizeObserver(report);
    observer.observe(el);
    window.addEventListener("resize", report);
    report();
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", report);
      root.style.removeProperty(CLEARANCE);
    };
  }, []);

  return (
    <div
      ref={bar}
      data-testid="page-actions"
      className="glim-page-actions pointer-events-none sticky bottom-0 z-10 mt-auto flex justify-end pb-4 max-md:pointer-events-auto max-md:bg-stone-ground max-md:py-3"
    >
      <div className="pointer-events-auto flex flex-wrap items-center justify-end gap-2.5">{children}</div>
    </div>
  );
}

/**
 * PageAction is one button in that corner. The one a page exists for is
 * `primary` and the only filled accent in the view. Below the desktop width
 * every action shows its glyph alone. One with a `question` asks it on the
 * first press and acts on the second, as ConfirmButton does.
 */
export function PageAction({
  label,
  glyph,
  onClick,
  primary = false,
  disabled = false,
  busy = false,
  title,
  hint,
  shake = false,
  question,
  warning,
  onArmedChange,
}: {
  label: string;
  /** Required, because a phone shows nothing else. */
  glyph: ReactNode;
  onClick: () => void;
  primary?: boolean;
  disabled?: boolean;
  busy?: boolean;
  /** What changes about the action: that it runs, or why it cannot. */
  title?: string;
  /** What the action is for, in an (i) on the button. */
  hint?: string;
  /** Plays the refusal. The caller keys the action on its failure count, so
   *  every failure plays it again. */
  shake?: boolean;
  question?: string;
  warning?: string;
  onArmedChange?: (armed: boolean) => void;
}) {
  const isDesktop = useIsDesktop();
  if (question) {
    return (
      <ConfirmButton
        label={label}
        labelKey={null}
        question={question}
        warning={warning}
        onConfirm={onClick}
        onArmedChange={onArmedChange}
        glyph={glyph}
        tone={primary ? "accent" : "subtle"}
        variant={isDesktop ? "default" : "icon"}
        glyphOnly={!isDesktop}
        disabled={disabled}
        busy={busy}
        title={title}
        hint={hint}
        className={shake ? "glim-btn-key glim-shake" : "glim-btn-key"}
      />
    );
  }
  return (
    <Button
      label={label}
      labelKey={null}
      glyph={glyph}
      tone={primary ? "accent" : "subtle"}
      variant={isDesktop ? "default" : "icon"}
      glyphOnly={!isDesktop}
      onClick={onClick}
      disabled={disabled}
      busy={busy}
      title={title}
      hint={hint}
      className={shake ? "glim-btn-key glim-shake" : "glim-btn-key"}
    />
  );
}
