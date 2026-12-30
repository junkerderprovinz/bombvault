import { useEffect, useId, useRef, type CSSProperties, type ReactNode } from "react";
import { createPortal } from "react-dom";

import { Badge } from "../../components/Badge";
import { InfoBubble } from "../../components/InfoBubble";
import { BottomSheet } from "../../components/mobile/BottomSheet";
import { SheetFoot } from "../../components/mobile/SheetFoot";
import { Selector, selectorTabId, type SelectorItem } from "../../components/Selector";
import { useBackCloses } from "../../lib/useBackCloses";
import { hueVars } from "../../lib/appearance";
import { focusableElements } from "../../lib/useConfirm";
import { useIsDesktop } from "../../lib/useMediaQuery";

/** InstanceWindow is the window a card of the grid opens: a centred box on
 *  the desktop and a full sheet on a phone. Its body scrolls between the
 *  heading and the footer, which holds the way out. */
export function InstanceWindow({
  title,
  hint,
  facts,
  footer,
  picker = false,
  closeOnBackdrop = true,
  onClose,
  children,
}: {
  title: string;
  /** What the window is for, as the (i) in its heading. */
  hint?: string;
  /** A line under the title. With it the desktop box is headed by the plain
   *  title and this line, without it by the title as a notch. */
  facts?: ReactNode;
  footer: ReactNode;
  /** A long window of steps: at most 85% of the screen tall, so the page
   *  stays in sight around it. */
  picker?: boolean;
  /** Off while the window holds typed input, which a stray press beside it
   *  would throw away. Escape and the footer still close it. */
  closeOnBackdrop?: boolean;
  /** Returning false keeps the window open, and Back with it. */
  onClose: () => void | boolean;
  children: ReactNode;
}) {
  const isDesktop = useIsDesktop();
  const boxRef = useRef<HTMLDivElement>(null);
  const closeRef = useRef(onClose);
  closeRef.current = onClose;
  useBackCloses(isDesktop, onClose);

  useEffect(() => {
    if (!isDesktop) return;
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const onKey = (e: KeyboardEvent) => {
      const box = boxRef.current;
      // A dialog opened from inside the window answers the keys first.
      const dialogs = document.querySelectorAll('[role="dialog"], [role="alertdialog"]');
      if (!box || dialogs[dialogs.length - 1] !== box) return;
      if (e.key === "Escape") {
        closeRef.current();
        return;
      }
      if (e.key !== "Tab") return;
      const focusables = focusableElements(box);
      if (focusables.length === 0) return;
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      const active = document.activeElement;
      const inside = active instanceof Node && box.contains(active);
      if (e.shiftKey && (!inside || active === first || active === box)) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && (!inside || active === last)) {
        e.preventDefault();
        first.focus();
      }
    };
    document.addEventListener("keydown", onKey);
    boxRef.current?.focus();
    return () => {
      document.removeEventListener("keydown", onKey);
      opener?.focus();
    };
  }, [isDesktop]);

  if (!isDesktop) {
    return (
      <BottomSheet
        open
        onClose={onClose}
        title={title}
        hint={hint}
        fullHeight
        headerClose={false}
        footer={<SheetFoot>{footer}</SheetFoot>}
      >
        <div className="flex flex-col gap-6 pb-4 pt-1">
          {facts && <p className="text-xs text-stone-textMuted wrap-anywhere">{facts}</p>}
          {children}
        </div>
      </BottomSheet>
    );
  }

  return createPortal(
    <div
      className="glim-modal-backdrop fixed inset-0 z-50 flex items-center justify-center overflow-y-auto p-4"
      onMouseDown={(e) => {
        if (closeOnBackdrop && e.target === e.currentTarget) onClose();
      }}
    >
      <div
        ref={boxRef}
        tabIndex={-1}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className={`glim-modal-card relative flex ${picker ? "max-h-[85vh]" : "max-h-[90vh]"} w-full max-w-3xl flex-col rounded-card bg-overlay shadow-(--elevation-modal) outline-none`}
      >
        {facts ? (
          <div className="flex flex-col gap-1 px-6 pt-6">
            <div className="flex items-center gap-1.5 text-title font-semibold text-stone-text wrap-anywhere">
              <h2>{title}</h2>
              {hint && <InfoBubble tip={hint} />}
            </div>
            <p className="text-sm text-stone-textSub wrap-anywhere">{facts}</p>
          </div>
        ) : (
          <div className="flex items-center px-6">
            <Badge as="div" tone="heading" size="heading" wrap>
              <h2>{title}</h2>
              {hint && <InfoBubble tip={hint} onAccent />}
            </Badge>
          </div>
        )}
        <div className="flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto px-6 pb-2 pt-6">{children}</div>
        <div data-dialog-actions className="flex flex-wrap items-center justify-end gap-2 px-6 pb-6 pt-4">{footer}</div>
      </div>
    </div>,
    document.body,
  );
}

/** WindowTabs splits what a window holds over a strip of tabs. On the desktop
 *  the open tab keeps a least height, so the window stays put when a short tab
 *  follows a long one. */
export function WindowTabs({
  items,
  label,
  active,
  onChange,
  children,
}: {
  items: SelectorItem[];
  label: string;
  active: string;
  onChange: (id: string) => void;
  children: ReactNode;
}) {
  const panel = useId();
  return (
    <>
      <Selector items={items} label={label} select="one" equalWidth hueOffset={0} panelId={panel} active={active} onChange={onChange} />
      <div id={panel} role="tabpanel" aria-labelledby={selectorTabId(panel, active)} className="flex flex-col gap-6 lg:min-h-80">
        {children}
      </div>
    </>
  );
}

/** WindowSection is one part of a window, under a plain title. The window is
 *  the card, so the section draws no surface of its own. */
export function WindowSection({
  title,
  hint,
  hueIndex,
  children,
}: {
  title: string;
  hint?: string;
  hueIndex: number;
  children: ReactNode;
}) {
  return (
    <section aria-label={title} className="glim-hue flex flex-col gap-4 [&+section]:mt-2" style={hueVars(hueIndex) as CSSProperties}>
      <div className="glim-subcard-title">
        <h3>{title}</h3>
        {hint && <InfoBubble tip={hint} />}
      </div>
      {children}
    </section>
  );
}

/** The entries of a section, with a line between them. */
export const ENTRY_LIST =
  "flex flex-col divide-y divide-stone-border/60 empty:hidden *:py-4 *:first:pt-0 *:last:pb-0";
