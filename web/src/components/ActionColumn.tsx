import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { focusByLetter, isTypeahead } from "@glimstone/core";
import { useT } from "../lib/i18n";
import { useBackCloses } from "../lib/useBackCloses";
import { IconClose } from "./navGlyphs";
import { PageAction } from "./PageActions";
import { useDialogKeys } from "./useConfirm";

export interface ColumnEntry {
  id: string;
  label: string;
  glyph: ReactNode;
  onSelect: () => void;
  /** Why the entry cannot be chosen, which holds it back. */
  reason?: string;
  /** The data-new and data-new-way values of what the entry stands in. */
  newId?: string;
  newWay?: string;
}

const EDGE = 16;

interface Corner {
  end: number;
  bottom: number;
  width: number;
}

/** How far the anchor's corner stands from the end and the bottom of the
 *  window and how wide it is, or a plain margin where it is not on the page. */
function cornerOf(anchor: HTMLElement | null, ground: DOMRect): Corner {
  const rect = anchor?.getBoundingClientRect();
  if (!rect || rect.width === 0) return { end: EDGE, bottom: EDGE, width: 0 };
  const rtl = document.documentElement.dir === "rtl";
  return {
    end: Math.max(0, rtl ? rect.left - ground.left : ground.right - rect.right),
    bottom: Math.max(0, ground.bottom - rect.bottom),
    width: rect.width,
  };
}

/**
 * ActionColumn opens a button into its choices, each a button of its own in a
 * column over the one that was pressed. The last entry is the nearest and
 * takes the focus. The ground, Escape and the button in the anchor's place
 * close it.
 */
export function ActionColumn({
  label,
  entries,
  anchor,
  onClose,
}: {
  /** What the choice is about, for a screen reader. */
  label: string;
  entries: ColumnEntry[];
  anchor: HTMLElement | null;
  onClose: () => void;
}) {
  const { t } = useT();
  const column = useRef<HTMLDivElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const [corner, setCorner] = useState<Corner | null>(null);
  useDialogKeys(true, column, onClose);
  useBackCloses(true, onClose);

  useLayoutEffect(() => {
    const place = () => {
      const ground = column.current?.parentElement;
      if (ground) setCorner(cornerOf(anchor, ground.getBoundingClientRect()));
    };
    place();
    window.addEventListener("resize", place);
    return () => window.removeEventListener("resize", place);
  }, [anchor]);

  const items = () => Array.from(menu.current?.querySelectorAll<HTMLElement>('[role="menuitem"]:not(:disabled)') ?? []);

  const placed = corner !== null;
  useLayoutEffect(() => {
    if (placed) items().pop()?.focus();
  }, [placed]);

  useEffect(() => {
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    return () => {
      if (document.activeElement === document.body) (anchor?.querySelector("button") ?? opener)?.focus();
    };
  }, [anchor]);

  function onKeyDown(e: KeyboardEvent) {
    const all = items();
    const at = all.indexOf(document.activeElement as HTMLElement);
    if (isTypeahead(e.nativeEvent)) {
      if (focusByLetter(all, e.key)) e.preventDefault();
    } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      all[(at + (e.key === "ArrowDown" ? 1 : -1) + all.length) % all.length]?.focus();
    } else if (e.key === "Home" || e.key === "End") {
      e.preventDefault();
      all[e.key === "Home" ? 0 : all.length - 1]?.focus();
    }
  }

  const leave = (e: { target: EventTarget; currentTarget: EventTarget }) => {
    if (e.target === e.currentTarget) onClose();
  };

  return createPortal(
    <div className="glim-modal-backdrop fixed inset-0 z-50" onClick={leave}>
      <div
        ref={column}
        onClick={leave}
        style={{ insetInlineEnd: corner?.end ?? EDGE, bottom: corner?.bottom ?? EDGE, visibility: corner ? "visible" : "hidden" }}
        className="glim-page-actions absolute flex max-w-[calc(100vw-1rem)] flex-col items-end gap-2.5"
      >
        <div ref={menu} role="menu" aria-label={label} onKeyDown={onKeyDown} onClick={leave} className="flex max-w-full flex-col items-end gap-2.5">
          {entries.map((entry, i) => (
            <span
              key={entry.id}
              data-new={entry.newId}
              data-new-way={entry.newWay}
              style={{ "--row-i": entries.length - 1 - i } as CSSProperties}
              className="glim-stagger-row flex max-w-full"
            >
              <button
                type="button"
                role="menuitem"
                disabled={entry.reason !== undefined}
                onClick={entry.onSelect}
                className="flex min-h-12 min-w-0 items-center gap-2.5 rounded-control bg-overlay px-4 py-2 text-start text-sm font-medium text-stone-text shadow-(--elevation-float) transition-colors enabled:hover:bg-accentRaised enabled:hover:text-accentContrast focus-visible:bg-accentRaised focus-visible:text-accentContrast disabled:text-off"
              >
                <span className="flex flex-none [&_svg]:h-5 [&_svg]:w-5">{entry.glyph}</span>
                <span className="flex min-w-0 flex-col">
                  <span>{entry.label}</span>
                  {entry.reason && <span className="max-w-72 text-xs font-normal text-stone-textSub wrap-anywhere">{entry.reason}</span>}
                </span>
              </button>
            </span>
          ))}
        </div>
        {/* As wide as the button it covers. */}
        <span style={{ minWidth: corner?.width }} className="flex *:grow">
          <PageAction primary label={t("common.cancel")} glyph={<IconClose />} onClick={onClose} />
        </span>
      </div>
    </div>,
    document.body,
  );
}
