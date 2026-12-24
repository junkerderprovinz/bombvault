// BottomNav is the phone's bottom bar, the counterpart of the desktop Sidebar.
// Layout mounts exactly one of the two.
//
// The bar is a normal-flow flex sibling of the `bv-main` scroller and never
// `position: fixed`. A fixed bar is an overlay the scroller ignores, so content
// would end up under it on a resizing viewport. As a shrink-0 sibling it keeps
// its own height, in both orientations and under the Android keyboard.
//
// The slots come from the navigation registry (lib/navModel.ts), which the
// sidebar renders from as well, four at most. Everything else a phone reaches
// opens from Settings, whose gear stands in the page's head.
//
// The bar shows glyphs only, at every width and whatever the label settings
// say: a quarter of a phone holds no page name in German, Greek or a dozen
// other languages. Each slot's word is its aria-label and opens the tip bubble.
import type { CSSProperties, MouseEvent } from "react";
import { NavLink, useLocation } from "react-router-dom";
import { useT } from "../../lib/i18n";
import { barDestinations, onDestination, type NavDestination } from "../../lib/navModel";
import { useNavHost } from "../../lib/usePlatform";
import { useNavCounts, type NavCount as Count } from "../../lib/navCounts";
import { hueVars } from "../../lib/appearance";
import { useLogoBursting } from "../../lib/useLogoHold";
import { useTipBubble } from "../../lib/useTipBubble";
import { NavCount } from "../NavCount";

// One bar slot: the glyph box centred in the full 56px (h-14) row, which is the
// touch target. The press scale reads the motion-engine token, so the app's
// motion levels govern it.
const slotBase =
  "glim-bar-slot flex min-w-11 items-center justify-center px-0.75 motion-safe:active:scale-[var(--motion-press-scale)]";

const glyphBox = "relative flex h-7 w-7 items-center justify-center rounded-control [&_svg]:h-7 [&_svg]:w-7";

// barVars places a slot in the bar: its rainbow hue, and its turn and first
// direction in the shake the overview's logo sends through the bar when it
// goes off, the way the rail's rows take it on the desktop.
function barVars(i: number): CSSProperties {
  return { ...hueVars(i), "--rail-i": i, "--rail-dir": i % 2 ? -1 : 1 } as CSSProperties;
}

export function BottomNav({ scrollMainToTop }: { scrollMainToTop: () => void }) {
  const { t } = useT();
  const location = useLocation();
  const slots = barDestinations(useNavHost());
  const counts = useNavCounts();
  const quaking = useLogoBursting();

  // NavLink's onClick runs before react-router's own handler, which leaves a
  // prevented event alone. Without the preventDefault a tap on the current slot
  // would push a duplicate history entry, and the first Back would seem to do
  // nothing.
  const tapDestination = (e: MouseEvent, to: string) => {
    if (location.pathname === to) {
      e.preventDefault();
      scrollMainToTop();
    }
  };

  return (
    <nav
      data-testid="bottom-nav"
      // Landmark name: the bar is the mobile counterpart of the desktop
      // Sidebar's <nav>, and a landmark needs an accessible name even though
      // exactly one of the two mounts at a time. Pinned by a source assert in
      // app/mobileShellSource.test.ts.
      aria-label={t("nav.mobileNavigation")}
      // Normal flow (see header): shrink-0 keeps the bar at its own height
      // while `main` flexes. The host paints nothing; the app's ground token
      // (the shell root's bg-stone-ground) is what shows around the
      // card; and the bottom safe-area padding sits below the card so the
      // card itself lifts off the screen edge on notched devices while the
      // slots stay a full h-14.
      className="shrink-0 bg-transparent pb-[var(--safe-area-bottom)]"
    >
      {/* The bar-card (see the header): the desktop rail's class, with its
          surface token, radius and light edge, inset from all four edges; each
          side takes the page gutter (1rem, the same floor the scroller's side
          paddings use)
          widened by its own safe area, so an edge never slides under a notch
          in landscape. The top margin is the card's own ground: the scroller
          above ends flush (its pb-0 contract), so without it the last card of
          every page would rest on the bar card's edge. Separation is shade,
          not a line: no border or ring on the card. Below 400px the card
          keeps half the gutter to leave the slots more room. */}
      <div
        className={`mt-2 ml-[max(1rem,var(--safe-area-left))] mr-[max(1rem,var(--safe-area-right))] max-[399px]:ml-[max(0.5rem,var(--safe-area-left))] max-[399px]:mr-[max(0.5rem,var(--safe-area-right))] mb-2 glim-sidebar ${quaking ? "glim-rail-quake" : ""}`}
      >
        {/* h-14 static height: svh semantics by construction; a fixed-height
            row never resizes when the dynamic viewport does (browser chrome,
            keyboard), which is the property that keeps the bar visible: static
            chrome sizes against svh semantics. The slots share the width
            equally, so the filled slot is as wide as the others. */}
        <div className="grid h-14 auto-cols-fr grid-flow-col">
          {slots.map((d, i) => (
            <BarSlot
              key={d.to}
              destination={d}
              hueIndex={i}
              count={d.count && counts[d.count]}
              onTap={(e) => tapDestination(e, d.to)}
            />
          ))}
        </div>
      </div>
    </nav>
  );
}

// One destination slot. NavLink drives the active language off the route
// (native aria-current), the same className-by-isActive shape the desktop
// rail's NavItem uses; no parallel active-state bookkeeping to keep in sync.
// `glim-hue`/`glim-hue-icon` ride unconditionally with the slot's own
// `hueIndex` (the caller's render-order rank, Sidebar's nextHue() semantics),
// and `glim-active` joins only the filled branch so index.css's
// `.glim-hue-icon:not(.glim-active)` guard leaves the filled slot's ink to
// currentColor; the rail's exact convention. The word is the aria-label and
// the tip bubble, so a bar of pictures is never unnamed.
function BarSlot({
  destination,
  hueIndex,
  count,
  onTap,
}: {
  destination: NavDestination;
  hueIndex: number;
  count?: Count;
  onTap: (e: MouseEvent) => void;
}) {
  const { t } = useT();
  const Icon = destination.icon;
  const label = t(destination.labelKey);
  const tooltip = useTipBubble(label);
  const counted = count && count.value > 0 ? count : undefined;
  // An aria-label replaces what the slot contains, the figure included, so the
  // name says both.
  const name = counted ? `${label}, ${counted.label}` : label;
  const here = onDestination(useLocation().pathname, destination);
  return (
    <>
      <NavLink
        to={destination.to}
        onClick={onTap}
        ref={tooltip.ref}
        aria-label={name}
        aria-describedby={tooltip.describedBy}
        {...tooltip.handlers}
        className={({ isActive }) =>
          `${slotBase} rounded-control glim-hue glim-hue-icon ${isActive || here ? "bg-accent text-accentContrast glim-active" : "text-stone-textMuted"}`
        }
        style={barVars(hueIndex)}
      >
        {/* The fill is the slot's, edge to edge; the glyph sits on it and
            takes the ink it was paired with (text-accentContrast): glyphs draw
            fill="currentColor" per navGlyphs' contract, so no svg utility is
            needed. The fill is paint-only: no padding, height or width token
            changes with it, which keeps the narrow-viewport no-overflow asserts
            and the 44px touch floor true by construction. */}
        <span className={glyphBox}>
          <Icon />
          {counted && <NavCount count={counted} quiet size="corner" className="absolute -end-2.5 -top-1" />}
        </span>
      </NavLink>
      {tooltip.bubble}
    </>
  );
}
