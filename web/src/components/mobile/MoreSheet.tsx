// MoreSheet; the mobile "More" column.
//
// The phone entries that have no slot in the bottom bar, in the sidebar's
// order: Anomalies while detection is on, the storage locations, and Instances
// when pinned. The places come from the navigation registry (lib/navModel.ts).
// Each one is a pill of its own in a column above the More slot, since a phone
// has no hover and only a button's shape says it can be pressed. Sign out is
// the first pill, search the last, nearest the thumb. The column has no card,
// heading or close button; the dimmed ground, Escape and Back close it.
//
// Pills sit on the colour engine like every rail row: each carries
// `glim-hue` + `hueVars(...)`, continuing the caller's rotation from
// hueOffset, and the pill whose route is current is filled, so a user who
// landed on /storage or /instances is never lost. Active detection rides
// NavLink's isActive, as the rail's NavItem and the bar's slots do.
//
// Tapping the already-current pill scrolls the scroller back to the top, as the
// bar does; the scroll is Layout's, passed down through BottomNav.
//
// Sign out is the sidebar footer's mechanism: best-effort logout, then a
// location reload that puts the login screen back. It is gated by the same
// authEnabled flag as the desktop footer. A page opened through the relay
// cannot sign out, so there the first pill says how the phone is signed in.
import { useEffect, useRef, type CSSProperties } from "react";
import { createPortal } from "react-dom";
import { NavLink, useLocation } from "react-router-dom";
import type { Settings } from "../../lib/api";
import { signOut as endSession } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { hueVars } from "../../lib/appearance";
import { moreDestinations } from "../../lib/navModel";
import { useDesktopApp } from "../../lib/usePlatform";
import { useNavCounts } from "../../lib/navCounts";
import { useNavPins } from "../../lib/navPins";
import { Badge } from "../Badge";
import { InfoBubble } from "../InfoBubble";
import { IconSearch, IconSignOut } from "../glyphs";
import { openQuickSearch } from "../../lib/quickSearchOpen";
import { IconFleet } from "../navGlyphs";
import { useBackCloses } from "../../lib/useBackCloses";

export interface MoreSheetProps {
  /** Whether the column is open (the trigger lives in BottomNav). */
  open: boolean;
  /** Every close path funnels here, including a pill's navigation, which
   *  closes the column so the destination is visible behind it. */
  onClose: () => void;
  /** Already-loaded settings, owned by Layout; the chrome performs no
   *  fetches of its own. */
  settings: Settings | null;
  /** Whether a login password exists. Gates the sign-out pill exactly like
   *  the desktop Sidebar footer (one flag, both surfaces). */
  authEnabled: boolean;
  /** The page came through the relay, where nobody signs in or out. */
  relayed?: boolean;
  /** Layout's tap-on-active scroll (the scroller is Layout's
   *  <main id="bv-main">); fired when an already-current pill is tapped. */
  scrollMainToTop: () => void;
  /** Where the hue rotation starts. The bar passes its slot count plus the
   *  More trigger's own position, so the pills continue the bar's rotation
   *  instead of replaying it; standalone mounts start at the palette's first
   *  colour. */
  hueOffset?: number;
}

const pillBase =
  "glim-more-pill glim-hue glim-hue-icon flex h-12 items-center gap-2.5 rounded-pill bg-stone-surface ps-4 pe-[1.125rem] text-body shadow-(--elevation)";

const FOCUSABLE = "a[href], button:not([disabled])";

export function MoreSheet({ open, onClose, settings, authEnabled, relayed = false, scrollMainToTop, hueOffset = 0 }: MoreSheetProps) {
  const { t } = useT();
  const location = useLocation();
  const pins = useNavPins(settings);
  const desktop = useDesktopApp();
  const rows = moreDestinations(settings, pins, desktop);
  const counts = useNavCounts();
  const columnRef = useRef<HTMLDivElement>(null);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;
  useBackCloses(open, onClose);

  // Focus goes to the first pill and returns to the More button on close,
  // unless something opened from a pill (the quick search) has taken it.
  useEffect(() => {
    if (!open) return;
    const active = document.activeElement;
    const trigger = active instanceof HTMLElement && active !== document.body ? active : null;
    const column = columnRef.current;
    column?.querySelector<HTMLElement>(FOCUSABLE)?.focus();
    return () => {
      const now = document.activeElement;
      const taken = now instanceof HTMLElement && now !== document.body && column !== null && !column.contains(now);
      if (!taken && trigger && document.contains(trigger)) trigger.focus();
    };
  }, [open]);

  useEffect(() => {
    if (!open) return;
    function onKeyDown(e: KeyboardEvent) {
      // A dialog opened from a pill stands after the column and gets the keys.
      const dialogs = document.querySelectorAll('[role="dialog"], [role="alertdialog"]');
      if (dialogs[dialogs.length - 1] !== columnRef.current) return;
      if (e.key === "Escape") {
        e.preventDefault();
        onCloseRef.current();
        return;
      }
      if (e.key !== "Tab" || !columnRef.current) return;
      const focusables = Array.from(columnRef.current.querySelectorAll<HTMLElement>(FOCUSABLE));
      if (focusables.length === 0) return;
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      const active = document.activeElement;
      const inside = active instanceof Node && columnRef.current.contains(active);
      if (e.shiftKey ? !inside || active === first : !inside || active === last) {
        e.preventDefault();
        (e.shiftKey ? last : first).focus();
      }
    }
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [open]);

  const signOut = async () => {
    await endSession();
    const g = globalThis as unknown as { location: { reload(): void } };
    g.location.reload();
  };

  // Pills stand top to bottom as sign out, the places, search. The hue
  // rotation and the rise both count from the other end, so the pill nearest
  // the bar is the first to rise and the first to take a colour.
  const signOutShown = relayed || authEnabled;
  const total = rows.length + 1 + (signOutShown ? 1 : 0);
  const rise = (position: number) => ({ "--row-i": total - 1 - position }) as CSSProperties;
  const first = signOutShown ? 1 : 0;
  const signOutHue = hueOffset + rows.length;
  const searchHue = signOutHue + 1;

  if (!open) return null;
  return createPortal(
    <>
      <div
        data-testid="more-scrim"
        aria-hidden="true"
        className="glim-modal-backdrop fixed inset-0 z-50"
        onClick={onClose}
      />
      <div
        ref={columnRef}
        data-testid="more-sheet"
        role="dialog"
        aria-modal="true"
        aria-label={t("nav.more")}
        className="fixed bottom-[calc(var(--safe-area-bottom)+4.5rem)] end-[max(1rem,var(--safe-area-right))] z-50 flex flex-col items-end gap-2.5 max-[399px]:end-[max(0.5rem,var(--safe-area-right))]"
      >
        {relayed ? (
          <div
            data-testid="more-relayed"
            className={`${pillBase} text-stone-textMuted`}
            style={{ ...hueVars(signOutHue), ...rise(0) } as CSSProperties}
          >
            <span className="flex h-5 w-5 items-center justify-center [&_svg]:h-5 [&_svg]:w-5">
              <IconFleet />
            </span>
            <span className="min-w-0 truncate">{t("auth.relaySignedIn")}</span>
            <InfoBubble tip={t("auth.relaySignedInHint")} />
          </div>
        ) : (
          authEnabled && (
            <button
              type="button"
              onClick={() => void signOut()}
              className={`${pillBase} text-stone-textMuted`}
              style={{ ...hueVars(signOutHue), ...rise(0) } as CSSProperties}
            >
              <span className="flex h-5 w-5 items-center justify-center [&_svg]:h-5 [&_svg]:w-5">
                <IconSignOut />
              </span>
              <span className="min-w-0 truncate">{t("auth.logout")}</span>
            </button>
          )
        )}
        {rows.map((d, i) => {
          const Icon = d.icon;
          const count = d.count && counts[d.count];
          return (
            <NavLink
              key={d.to}
              to={d.to}
              // The column's own history entry is the one on top, and the
              // destination takes its place, so Back from there returns to
              // the page the column was opened on.
              replace
              onClick={(e) => {
                // Link checks defaultPrevented before navigating, so a tap on
                // the current page scrolls to the top instead of stacking a
                // duplicate history entry.
                if (location.pathname === d.to) {
                  e.preventDefault();
                  scrollMainToTop();
                }
                onClose();
              }}
              className={({ isActive }) =>
                `${pillBase} ${isActive ? "!bg-accent text-accentContrast glim-active" : "text-stone-text"}`
              }
              style={{ ...hueVars(hueOffset + i), ...rise(first + i) } as CSSProperties}
            >
              <span className="flex h-5 w-5 items-center justify-center [&_svg]:h-5 [&_svg]:w-5">
                <Icon />
              </span>
              <span className="min-w-0 truncate">{t(d.labelKey)}</span>
              {count && count.value > 0 && (
                <Badge tone={count.tone} size="small" ariaLabel={count.label} className="shrink-0">
                  {count.value}
                </Badge>
              )}
            </NavLink>
          );
        })}
        <button
          type="button"
          onClick={() => {
            onClose();
            openQuickSearch();
          }}
          aria-haspopup="dialog"
          className={`${pillBase} text-stone-text`}
          style={{ ...hueVars(searchHue), ...rise(total - 1) } as CSSProperties}
        >
          <span className="flex h-5 w-5 items-center justify-center [&_svg]:h-5 [&_svg]:w-5">
            <IconSearch />
          </span>
          <span className="min-w-0 truncate">{t("backups.search")}</span>
        </button>
      </div>
    </>,
    document.body,
  );
}
