import { useEffect, useRef } from "react";
import { createPortal } from "react-dom";
import { COFFEE_LOGO_SVG } from "@glimstone/core/appMarks";
import { BrandMark } from "@glimstone/react/ReadmeButton";
import { Button } from "./Button";
import { IconClose } from "./navGlyphs";
import { WindowLead } from "./WindowLead";
import { useT } from "../lib/i18n";
import { COFFEE_WIDGET } from "../lib/donate";

// The Buy Me a Coffee window: BMAC's own widget inside a house window, so a
// donor pays without leaving the app. The widget keeps BMAC's look and every
// payment BMAC offers there, card and wallet included.
//
// The About card mounts it only while it is open, so nothing from BMAC loads before
// somebody asks for it.

export function CoffeeDialog({ onClose }: { onClose: () => void }) {
  const { t } = useT();
  const cardRef = useRef<HTMLDivElement>(null);
  const title = "Buy Me a Coffee";

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    document.addEventListener("keydown", onKey);
    cardRef.current?.focus();
    return () => document.removeEventListener("keydown", onKey);
  }, [onClose]);

  return createPortal(
    <div
      className="glim-modal-backdrop fixed inset-0 z-50 flex items-center justify-center p-4"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      {/* As tall as the screen allows less a margin: BMAC's payment step is
          about 1200px, and every pixel here is scrolling a donor is spared. */}
      <div
        ref={cardRef}
        tabIndex={-1}
        role="dialog"
        aria-modal="true"
        aria-labelledby="coffee-title"
        className="glim-modal-card glim-window glim-window--picture h-[calc(100vh-7rem)]"
      >
        <WindowLead
          id="coffee-title"
          named
          picture={
            <span className="glim-window-logo glim-window-logo--wordmark glim-tile-coffee">
              <BrandMark svg={COFFEE_LOGO_SVG} />
            </span>
          }
          title={title}
          sub={t("about.donateAppeal")}
          hint={t("about.coffeeIntro")}
        />

        <div className="glim-give-body">
          <div className="flex min-h-0 flex-1 rounded-card bg-stone-surface2 p-2">
            {/* White behind the frame so the first paint is not a dark hole on
                the dark theme; BMAC's page is light either way. */}
            <iframe
              src={COFFEE_WIDGET}
              title={title}
              allow="payment"
              className="min-h-0 w-full flex-1 rounded-control border-0 bg-white"
            />
          </div>
        </div>

        <div className="glim-modal-foot">
          <Button label={t("common.close")} labelKey="common.close" glyph={<IconClose />} tone="neutral" onClick={onClose} />
        </div>
      </div>
    </div>,
    document.body
  );
}
