// MoreSheet; the mobile "More" sheet.
//
// The phone entries that have no slot in the bottom bar, in the sidebar's
// order: Anomalies while detection is on, the storage locations, and Instances
// when pinned. The rows come from the navigation registry (lib/navModel.ts).
// The sheet fills only the body of the BottomSheet primitive: title row, close
// button, dismissal, focus trap, scroll containment and safe area are the
// primitive's.
//
// Rows sit on the colour engine like every rail row: each carries
// `glim-hue` + `hueVars(...)`, continuing the caller's rotation
// from hueOffset (the bar passes its slot count plus the trigger's own
// position, so the sheet never replays the bar's colours), and the row
// whose route is current is filled; the whole row takes the accent edge
// to edge and its marks take the paired ink via currentColor; so a user who
// landed on /storage or /instances is never lost: no bar slot is active there,
// this row is. Active detection rides NavLink's isActive, the same
// className-by-isActive shape the rail's NavItem and the bar's slots use;
// no parallel active-state bookkeeping.
//
// The storage locations are always among the rows, so the sheet has content on
// every instance and the bar's More trigger can render unconditionally.
//
// Tap-on-active parity with the bar: tapping the already-current row scrolls
// the scroller back to the top; the mechanism is Layout's
// <main id="bv-main"> scroll, passed down through BottomNav, so this file
// never queries the DOM for the scroller itself.
//
// The Anomalies row carries the rail's count of open critical and warning
// findings, since this sheet is where a phone keeps that row. Here the figure
// wears its status colour: the row is a list entry, and nothing else on it
// says how bad the findings are.
//
// Sign-out: the sidebar footer's row re-expressed at the bottom of the
// sheet, visually muted (muted text token, power glyph) and with no
// confirmation; the exact Sidebar signOut mechanism copied verbatim
// (best-effort logout, then a location reload, which is what puts the login
// screen back). Gated by the same authEnabled flag as the desktop footer,
// so an instance without a password offers the row on neither surface. A
// page opened through the relay cannot sign out, so there the row says how
// the phone is signed in instead.
import { NavLink, useLocation } from "react-router-dom";
import type { CSSProperties } from "react";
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
import { BottomSheet } from "./BottomSheet";

export interface MoreSheetProps {
  /** Whether the sheet is open (the trigger lives in BottomNav). */
  open: boolean;
  /** Every close path funnels here; including a row navigation, which
   *  closes the sheet so the destination is visible behind it. */
  onClose: () => void;
  /** Already-loaded settings, owned by Layout; the chrome performs no
   *  fetches of its own. */
  settings: Settings | null;
  /** Whether a login password exists. Gates the sign-out row exactly like
   *  the desktop Sidebar footer (one flag, both surfaces). */
  authEnabled: boolean;
  /** The page came through the relay, where nobody signs in or out. */
  relayed?: boolean;
  /** Layout's tap-on-active scroll (the scroller is Layout's
   *  <main id="bv-main">); fired when an already-current row is tapped. */
  scrollMainToTop: () => void;
  /** Where this sheet's hue rotation starts. The bar passes its slot count
   *  plus the More trigger's own position, so the sheet's rows continue the
   *  bar's rotation instead of replaying it; standalone mounts (the
   *  default 0) start at the palette's first colour. */
  hueOffset?: number;
}

// One row (destination or sign-out alike): 52px minimum height
// (min-h-[3.25rem], the iOS list cell measure); comfortably over the 44px
// touch floor; the padding never carries the floor, the min-height does.
const rowBase = "flex min-h-[3.25rem] items-center gap-3 rounded-control px-3 text-body hover:bg-hover";

export function MoreSheet({ open, onClose, settings, authEnabled, relayed = false, scrollMainToTop, hueOffset = 0 }: MoreSheetProps) {
  const { t } = useT();
  const location = useLocation();
  const pins = useNavPins(settings);
  const desktop = useDesktopApp();
  const rows = moreDestinations(settings, pins, desktop);
  const counts = useNavCounts();

  // The Sidebar footer's signOut, copied verbatim (Sidebar.tsx): best-effort
  // logout; a failed call must never trap the user in a signed-out UI;
  // then the reload that re-runs the auth gate and puts the login screen
  // back. No confirmation dialog: a password is the confirmation.
  const signOut = async () => {
    await endSession();
    const g = globalThis as unknown as { location: { reload(): void } };
    g.location.reload();
  };

  // Hue positions: one sequence through the sheet starting at hueOffset, in
  // render order. The offset is what keeps the sheet inside the bar's
  // rotation: the bar's slots and the More trigger already consumed the
  // palette's first positions, and replaying them here would paint the same
  // colour twice on one screen.
  const signOutHue = hueOffset + rows.length;
  const searchHue = signOutHue + 1;

  return (
    <BottomSheet open={open} onClose={onClose} title={t("nav.more")}>
      <div data-testid="more-sheet" className="flex flex-col gap-1 py-2">
        {rows.map((d, i) => {
          const Icon = d.icon;
          const count = d.count && counts[d.count];
          return (
            <NavLink
              key={d.to}
              to={d.to}
              // The open sheet's own history entry is the one on top, and the
              // destination takes its place, so Back from there returns to
              // the page the sheet was opened on.
              replace
              onClick={(e) => {
                // NavLink's onClick fires before react-router's own Link
                // handler, and Link checks event.defaultPrevented before
                // navigating; preventDefault() on a tap-on-active suppresses
                // the re-navigation (the bar slot's exact contract; an
                // unsuppressed tap would stack a duplicate history entry).
                // The close below fires in both cases: the navigate case
                // closes the sheet so the destination is visible behind it,
                // and the tap-on-active case reveals the scroller it just
                // sent back to the top.
                if (location.pathname === d.to) {
                  e.preventDefault();
                  scrollMainToTop();
                }
                onClose();
              }}
              className={({ isActive }) =>
                `${rowBase} glim-hue glim-hue-icon ${isActive ? "bg-accent text-accentContrast glim-active" : "text-stone-text"}`
              }
              style={hueVars(hueOffset + i) as CSSProperties}
            >
              {/* 20px glyph; the rail's glim-nav-row sizing (the generated
                  glyphs come out at 16px and are scaled up here, exactly as
                  index.css scales them for the Sidebar). */}
              <span className="flex h-5 w-5 items-center justify-center [&_svg]:h-5 [&_svg]:w-5">
                <Icon />
              </span>
              <span className="min-w-0 truncate">{t(d.labelKey)}</span>
              {count && count.value > 0 && (
                <Badge tone={count.tone} size="small" ariaLabel={count.label} className="ms-auto shrink-0">
                  {count.value}
                </Badge>
              )}
            </NavLink>
          );
        })}
        {/* The search stands below the pages. A phone has no shortcut for it. */}
        <button
          type="button"
          onClick={() => {
            onClose();
            openQuickSearch();
          }}
          aria-haspopup="dialog"
          className={`${rowBase} w-full glim-hue glim-hue-icon text-stone-text`}
          style={hueVars(searchHue) as CSSProperties}
        >
          <span className="flex h-5 w-5 items-center justify-center [&_svg]:h-5 [&_svg]:w-5">
            <IconSearch />
          </span>
          <span className="min-w-0 truncate">{t("backups.search")}</span>
        </button>
        {/* Sign-out is the last row of the sheet, set off by spacing alone
            (the sheets carry no lines). Muted text token, visually quiet next
            to the rows above it, exactly as the desktop footer's row reads.
            The door glyph is the rail's; the power symbol means shutting a VM
            down. */}
        {relayed ? (
          <div
            data-testid="more-relayed"
            className="mt-2 flex min-h-[3.25rem] items-center gap-3 px-3 pt-2 text-body text-stone-textMuted glim-hue glim-hue-icon"
            style={hueVars(signOutHue) as CSSProperties}
          >
            <span className="flex h-5 w-5 items-center justify-center [&_svg]:h-5 [&_svg]:w-5">
              <IconFleet />
            </span>
            <span className="min-w-0 truncate">{t("auth.relaySignedIn")}</span>
            <InfoBubble tip={t("auth.relaySignedInHint")} />
          </div>
        ) : authEnabled && (
          <div className="mt-2 pt-2">
            <button
              type="button"
              onClick={() => void signOut()}
              className={`${rowBase} w-full glim-hue glim-hue-icon text-stone-textMuted`}
              style={hueVars(signOutHue) as CSSProperties}
            >
              <span className="flex h-5 w-5 items-center justify-center [&_svg]:h-5 [&_svg]:w-5">
                <IconSignOut />
              </span>
              <span className="min-w-0 truncate">{t("auth.logout")}</span>
            </button>
          </div>
        )}
      </div>
    </BottomSheet>
  );
}
