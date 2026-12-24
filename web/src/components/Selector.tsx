// Selector is the app's one horizontal selector. Tabs, filter bars, segmented
// controls and pickers all render through it, so they cannot drift apart
// (design-language.md, "The one horizontal selector").
//
// The strip is a single tab stop. Arrow keys, Home and End move between
// segments with a roving tabindex, and the arrows follow the reading direction
// under dir="rtl". With select="one" moving also selects, as in a tab strip;
// with select="many" the segments are toggle buttons. A strip that saves a
// setting takes activation="manual" and is a radio group instead, since a tab
// strip promises a panel that changes.
//
// The strip spans its box and its segments share the width, so a card of
// stacked selectors ends in one edge. A strip that shares a toolbar row with a
// search field or buttons passes `inline` and hugs its segments instead. Every
// strip keeps to one row: it never wraps or scrolls and no label takes a
// second line. Where the labels do not fit, a strip with a glyph on every
// segment shows the glyphs alone. A strip of one then turns into SelectField,
// every label whole in its list, and a strip of many cuts its long labels
// short, since a dropdown holds one value.
//
// Under rainbow a selector that sets a value wears one colour, its place among
// the page's selectors (lib/selectorHue.ts), on its chosen segment, and the
// segments not chosen stay without colour. A tab strip, which picks a page
// rather than a value, keeps a colour per tab.
//
// A caption such as "Sort by:" belongs in a plain <span> outside the component,
// not a <label> around the row: a label around several tabs forwards its clicks
// to the first one and gives screen readers that tab's name.
import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { hueVars } from "../lib/appearance";
import { countSelector } from "../lib/selectorHue";
import { useLabelMode } from "../lib/useLabelMode";
import type { ControlAxis } from "../lib/controls";
import { hidesLabel, labelWidth } from "../lib/controls";
import { useTipBubble } from "../lib/useTipBubble";
import { segmentFit, type SegmentFit } from "../lib/segmentLayout";
import { SelectField } from "./SelectField";

export interface SelectorItem {
  /** Stable id, handed back by onChange. */
  id: string;
  label: string;
  /** Glyph before the label. In a tab strip it is tinted with its tab's hue. */
  icon?: ReactNode;
  disabled?: boolean;
  /** Why the segment is in its state, such as "pick a target folder first" on
   *  a disabled chip. It goes into the tooltip rather than a native title,
   *  which keyboard users never see. */
  title?: string;
  /** Shows only `icon` in every label mode except text. `label` stays the
   *  button's accessible name. */
  iconOnly?: boolean;
  /** Tooltip on hover and focus, for a label too terse to stand alone
   *  ("Local" → "Local path on this host"). A segment whose label is hidden
   *  falls back to the label. */
  tip?: string;
}

export type SelectorSize = "sm" | "md" | "lg";

/** "well" sets flush segments in a shared groove, and only the chosen one is
 *  filled. Without `equalWidth` it is the small scale for strips that repeat
 *  per card; with `equalWidth` and size="lg" it is the big page-level picker.
 *  "chip" gives every segment a pill of its own, for a row of disclosure
 *  toggles that open sections rather than choose a value. */
export type SelectorVariant = "chip" | "well";

interface SelectorCommon {
  items: SelectorItem[];
  /** Accessible name for the strip, e.g. "Sort", "Settings sections". */
  label: string;
  /** `md` (default) is the card and toolbar scale, `sm` the dense strip
   *  (heatmap domains, weekday pills), `lg` the page-level scale (Settings
   *  tabs and pickers). */
  size?: SelectorSize;
  /** Give segments the button height (`--btn-h`) instead of a padding-derived
   *  one, for a strip beside a real Button. Opt-in because a strip cannot see
   *  its neighbours, and the dense strips should stay short. */
  buttonHeight?: boolean;
  /** Take a colour under rainbow. Default true. Turn it off where the colour
   *  means nothing, such as a single-item strip (Recovery's StepDisclosure),
   *  not for looks. */
  hue?: boolean;
  /** Makes the strip a tab strip for colour: each segment keeps its own
   *  palette position, counting from here. Without it the selector sets a
   *  value and takes its colour from its place on the page. */
  hueOffset?: number;
  variant?: SelectorVariant;
  /** Pin every segment to the widest one's measured width, at least
   *  MIN_PINNED_WIDTH where the row has room for it, instead of letting each
   *  hug its label. Under "well" it also fixes the height at `--badge-md`,
   *  which makes the big page-level picker. Where the pinned widths do not
   *  fit the row, the segments share it by their labels. */
  equalWidth?: boolean;
  /** Hug the segments instead of spanning the box, for a strip that shares a
   *  toolbar row with a search field or buttons. */
  inline?: boolean;
  /** Share the row evenly without a pinned width, up to MAX_PINNED_WIDTH
   *  each, for page tabs. Overrides `equalWidth` and `inline`. */
  fit?: boolean;
  /** Disables every item (e.g. SourceToggle mid-restore). A per-item
   *  `disabled` still applies on top of this. */
  disabled?: boolean;
  /** "manual" moves focus with the arrow keys, Home and End and chooses only on
   *  Space, Enter or a click, as a radio group inside a toolbar does. For
   *  select="one". */
  activation?: "auto" | "manual";
  /** The id of the panel a tab strip switches. The chosen tab names it as the
   *  panel it controls, and the panel takes its name from that tab through
   *  selectorTabId. */
  panelId?: string;
  /** The change in lib/whatsNew.ts the strip is, which puts its dot on it. */
  newId?: string;
  className?: string;
}

/** selectorTabId is the id of a tab in a strip that switches `panelId`. */
export function selectorTabId(panelId: string, itemId: string): string {
  return `${panelId}-tab-${itemId}`;
}

export type SelectorProps =
  | (SelectorCommon & {
      select?: "one";
      active: string | null;
      onChange: (id: string) => void;
    })
  | (SelectorCommon & {
      select: "many";
      active: ReadonlySet<string>;
      onChange: (id: string) => void;
    });

// Kept as separate fields because segments mix them: a reactive strip drops the
// gap, and segmentPadding swaps the padding for the button-height box.
const SIZE: Record<
  SelectorSize,
  { gap: string; padding: string; glyphPadding: string; text: string }
> = {
  sm: { gap: "gap-1", padding: "px-2 py-0.5", glyphPadding: "px-2 glim-seg-btn", text: "text-xs" },
  md: { gap: "gap-1.5", padding: "px-3 py-1", glyphPadding: "px-3 glim-seg-btn", text: "text-xs" },
  // `glim-seg` sets the page-level height instead of the padding, so the strip
  // neither shrinks in glyph mode nor sits lower than a button.
  lg: { gap: "gap-2", padding: "px-3 glim-seg", glyphPadding: "px-3 glim-seg", text: "text-sm" },
};

/**
 * segmentPadding gives a segment with a glyph, or any segment of a strip beside
 * a button, the button height, since a box sized by its text comes out shorter
 * than the controls around it. Text-only strips keep the compact padding, and
 * grow to the button height only under a coarse pointer, where a 20px pill is
 * too small to hit. A well is a row of targets with nothing between them, so
 * under a finger its segments take the taller key height.
 */
function segmentPadding(size: SelectorSize, hasGlyph: boolean, buttonHeight: boolean, well: boolean): string {
  if (hasGlyph || buttonHeight) return well ? `${SIZE[size].glyphPadding} ${WELL_TOUCH}` : SIZE[size].glyphPadding;
  return `${SIZE[size].padding} ${well ? WELL_TOUCH : "pointer-coarse:min-h-(--btn-h)"}`;
}

const WELL_TOUCH = "pointer-coarse:min-h-(--btn-h-key)";

// The width a track asks of a box that sizes to its content while it reads
// its room and once its labels do not fit: more than any box can give, so
// the box gives what it has.
const WHOLE_ROOM = "100vw";

// MIN_PINNED_WIDTH is the narrowest a pinned segment gets. The shared floor
// keeps the pinned strips on one page at one width instead of each following
// its own widest label; a label that needs more still gets it, up to
// MAX_PINNED_WIDTH, so one long translation does not widen every segment of
// its strip. Past that the row is laid out by its labels.
export const MIN_PINNED_WIDTH = 200;
export const MAX_PINNED_WIDTH = 352;

/**
 * pinnedWidth is the width every pinned segment gets: the widest label within
 * the cap, and the shared floor where the row holds that many. On a phone the
 * floor gives way to an even share of the row, so two short options sit side
 * by side instead of one above the other. The share is rounded down, since an
 * exact one comes back a hair short of fitting.
 */
export function pinnedWidth(widest: number, count: number, room: number, gap: number): number {
  const share = Math.floor((room - gap * (count - 1)) / count);
  return Math.min(Math.max(widest, Math.min(MIN_PINNED_WIDTH, share)), MAX_PINNED_WIDTH);
}

/**
 * segmentWidths measures each segment with its label on one line. The
 * segments are held to their flex share, so each is set to the size being
 * read and given its own style back straight after. The width comes from the
 * computed style, since a window's scale-in animation shrinks the bounding
 * box.
 */
function segmentWidths(segs: HTMLElement[]): number[] {
  const own = segs.map((s) => s.style.cssText);
  for (const s of segs) Object.assign(s.style, { flex: "none", width: "max-content", minWidth: "0", maxWidth: "none" });
  const oneLine = segs.map((s) => parseFloat(getComputedStyle(s).width));
  segs.forEach((s, i) => (s.style.cssText = own[i]));
  return oneLine;
}

/**
 * How a strip holds its one row. `pinned` is the width its segments are
 * pinned to while they fit at it, or 0 for a strip that does not pin. `row`
 * is the width of its segments side by side, and `hug` that of a hugging
 * track around them; both are 0 once they do not fit and the track takes the
 * whole box.
 */
export interface SelectorLayout extends SegmentFit {
  pinned: number;
  row: number;
  hug: number;
}

const sameLayout = (a: SelectorLayout | null, b: SelectorLayout) =>
  !!a &&
  a.fit === b.fit &&
  Math.abs(a.pinned - b.pinned) < 0.5 &&
  Math.abs(a.row - b.row) < 0.5 &&
  Math.abs(a.hug - b.hug) < 0.5 &&
  a.cut.join() === b.cut.join();

/**
 * selectorFlex is the flex style of every segment and the style of the track,
 * from the measured layout.
 *
 * Pinned segments that fit keep the pinned width as their floor and grow into
 * an even share of a spanning track; in a hugging track they start from it
 * and the track ends where they do. Segments laid out by their labels start
 * from them and share out what is left, so a long name such as
 * "Benachrichtigungen" keeps its words while the short ones give up room.
 * Squeezed or cut short, they take even shares of the row, and their floor
 * gives way so the row never overflows its box. Behind a dropdown they are
 * hidden, and the track takes the whole box as it does for cut labels.
 *
 * The track's labels do not size it (`contain: inline-size`), so a hugging
 * track is given its width here: its segments side by side while they fit,
 * the whole box once they do not. A box that sizes to its content, such as
 * SettingRow's control box, would then size to nothing, so the track also
 * names the width it wants: its row while that fits, and the screen's once it
 * does not, which such a box caps at the room it has.
 */
export function selectorFlex({ layout, inline, fit }: { layout: SelectorLayout | null; inline: boolean; fit: boolean }): {
  segment: Record<string, string>;
  track: Record<string, string>;
} {
  const mode = layout?.fit ?? "even";
  const pinned = layout?.pinned ?? 0;
  const cap: Record<string, string> = fit ? { maxWidth: `${MAX_PINNED_WIDTH}px` } : {};
  const segment: Record<string, string> =
    mode === "squeezed" || mode === "list" || mode === "truncated"
      ? { flex: "1 1 0", minWidth: "0", ...cap }
      : fit
        ? { flex: mode === "content" ? "1 0 auto" : "1 1 0", minWidth: "0", ...cap }
        : mode === "even" && pinned > 0
          ? inline
            ? { flex: `1 0 ${pinned}px` }
            : { flex: "1 1 0", minWidth: `${pinned}px` }
          : { flex: "1 0 auto" };
  const track: Record<string, string> = layout
    ? {
        containIntrinsicInlineSize: layout.row ? `${layout.row}px` : WHOLE_ROOM,
        ...(inline && { width: layout.hug ? `${layout.hug}px` : "100%" }),
      }
    : {};
  return { segment, track };
}

// The navigation math is pure so Selector.test.ts can cover it without a DOM.

export type SelectorNavKey = "ArrowRight" | "ArrowLeft" | "Home" | "End";
const NAV_KEYS: readonly string[] = ["ArrowRight", "ArrowLeft", "Home", "End"];

/**
 * stepFor returns the index step for an arrow key. ArrowRight moves one segment
 * to the right on screen, which under RTL is one index back.
 */
export function stepFor(key: SelectorNavKey, rtl: boolean): -1 | 0 | 1 {
  if (key === "ArrowRight") return rtl ? -1 : 1;
  if (key === "ArrowLeft") return rtl ? 1 : -1;
  return 0; // Home/End jump rather than step
}

/**
 * nextFocusIndex returns the roving-tabindex target for a key press. Home and
 * End jump to the ends, arrows step and wrap around. With nothing focused yet
 * (current < 0) it starts at the first item; an empty strip returns -1.
 */
export function nextFocusIndex(
  key: SelectorNavKey,
  current: number,
  count: number,
  rtl: boolean,
): number {
  if (count <= 0) return -1;
  if (key === "Home") return 0;
  if (key === "End") return count - 1;
  if (current < 0) return 0;
  const step = stepFor(key, rtl);
  return (current + step + count) % count;
}

/**
 * rovedIndex returns the item that holds tabIndex 0, the strip's one tab stop.
 * That is the active item unless it is disabled, then the first enabled one, so
 * a strip whose active item was disabled under it (Files' "original" chip
 * losing its target path) stays reachable. With every item disabled it is 0.
 */
export function rovedIndex(disabled: boolean[], activeIndex: number): number {
  if (activeIndex >= 0 && !disabled[activeIndex]) return activeIndex;
  const firstEnabled = disabled.findIndex((d) => !d);
  return firstEnabled >= 0 ? firstEnabled : 0;
}

// SelectorTab is one segment, a component of its own so that each segment can
// hold its own tooltip hook.
interface SelectorTabProps {
  item: SelectorItem;
  /** A tab of a tablist, a radio of a radio group, or a pressed button. */
  kind: "tab" | "radio" | "toggle";
  on: boolean;
  disabled: boolean;
  roved: boolean;
  className: string;
  style?: CSSProperties;
  /** How the segment sits in the row. It goes on whatever element is the
   *  row's flex item, the button or the span a disabled tip wraps it in. */
  flex: CSSProperties;
  /** Shows the glyph alone because the labels do not fit the strip's row.
   *  The label stays in the DOM as the accessible name, and so the strip can
   *  measure it again. */
  squeezed: boolean;
  /** The label is cut short to keep the strip to its row. */
  cut: boolean;
  /** The strip shows its dropdown, and the segment is only there to be
   *  measured. */
  listed: boolean;
  onSelect: () => void;
  /** The label-mode axis the strip follows; see labelAxis in Selector. */
  axis: ControlAxis;
  panelId?: string;
}

function SelectorTab({
  item,
  kind,
  on,
  disabled,
  roved,
  className,
  style,
  flex,
  squeezed,
  cut,
  listed,
  onSelect,
  axis,
  panelId,
}: SelectorTabProps) {
  const labelMode = useLabelMode(axis);

  const nameHidden = !!item.iconOnly || (hidesLabel(labelMode) && !!item.icon);
  // Reactive mode brings the label back on hover. Not for `iconOnly`: that
  // segment sits in a strip with no room for words (PathModeSwitch in a path
  // row), and a label mode must not override the call site.
  const reactive = labelMode === "reactive" && !!item.icon && !item.iconOnly;

  // A `tip` is written as the fuller version of the label, so it stands in for
  // the label instead of joining it; without one a hidden label is used.
  // `title`, the reason for the segment's state, is appended. Identical parts
  // collapse because the Settings tab strip passes `title: label` for its
  // truncated labels.
  const explains = item.tip ?? (nameHidden || squeezed || cut ? item.label : undefined);
  const tip = [...new Set([explains, item.title].filter(Boolean))].join(": ") || undefined;
  // No bubble in reactive mode, where hovering brings the words back. A
  // disabled segment keeps it: it takes no hover, so its tip is the only thing
  // that says why.
  const tooltip = useTipBubble(reactive && !disabled ? undefined : tip, disabled);

  // A disabled segment takes no hover or focus, so its tip needs a
  // description that is there from the start rather than one that exists
  // only while the bubble happens to be open.
  const descId = useId();
  const hiddenDescId = disabled && tip ? descId : undefined;

  return (
    <>
      {tooltip.wrap(
        <button
          ref={tooltip.ref}
          type="button"
          data-sel-id={item.id}
          id={panelId && kind === "tab" ? selectorTabId(panelId, item.id) : undefined}
          role={kind === "toggle" ? undefined : kind}
          aria-selected={kind === "tab" ? on : undefined}
          aria-controls={panelId && kind === "tab" && on ? panelId : undefined}
          aria-checked={kind === "radio" ? on : undefined}
          aria-pressed={kind === "toggle" ? on : undefined}
          aria-label={nameHidden ? item.label : undefined}
          aria-describedby={hiddenDescId ?? tooltip.describedBy}
          aria-hidden={listed || undefined}
          disabled={disabled}
          tabIndex={roved && !listed ? 0 : -1}
          style={
            reactive
              ? ({ ...style, ...flex, "--reactive-chars": labelWidth(item.label) } as CSSProperties)
              : { ...style, ...flex }
          }
          className={`${className}${reactive ? " glim-reactive" : ""}`}
          onClick={onSelect}
          {...tooltip.handlers}
        >
          {/* A segment without a glyph keeps its text in every mode: an empty
              segment is unusable, an uneven strip only looks odd. */}
          {labelMode !== "text" && item.icon}
          {reactive ? (
            /* No `truncate` here: it would fight the max-width reveal. */
            <span data-sel-label className="glim-label-reactive">
              {item.label}
            </span>
          ) : (
            (labelMode === "text" || !item.iconOnly) &&
            (!hidesLabel(labelMode) || !item.icon) && (
              <span data-sel-label className={squeezed ? "sr-only" : "truncate"}>
                {item.label}
              </span>
            )
          )}
        </button>,
        flex,
      )}
      {hiddenDescId && (
        <span id={hiddenDescId} className="sr-only">
          {tip}
        </span>
      )}
      {tooltip.bubble}
    </>
  );
}

export function Selector(props: SelectorProps) {
  const {
    items,
    label,
    size = "md",
    buttonHeight = false,
    hue = true,
    hueOffset,
    variant = "well",
    equalWidth = false,
    inline = false,
    fit = false,
    disabled = false,
    activation = "auto",
    panelId,
    newId,
    className = "",
  } = props;
  const well = variant === "well";
  const hugs = inline && !fit;

  // `lg` strips are the page-level tabs and pickers and follow the Tabs label
  // mode; smaller strips sit in form rows beside buttons and follow the Buttons
  // mode. It is the same split `.glim-seg` and `.glim-seg-btn` draw in the
  // stylesheet.
  const labelAxis: ControlAxis = size === "lg" ? "tabs" : "buttons";
  // Pinning is decided for the whole row, so the strip reads the mode as well.
  const labelModeForStrip = useLabelMode(labelAxis);

  // A strip whose labels are all off screen does not pin: the pinned width is
  // measured from text and floored at MIN_PINNED_WIDTH, which around a lone
  // glyph is only empty pill. The `lg` tabs are exempt, so the Settings tab row
  // stays a row of equal tabs in glyph mode.
  const labelsOffScreen = hidesLabel(labelModeForStrip) && items.every((i) => !!i.icon);
  const reactiveStrip = labelModeForStrip === "reactive" && items.every((i) => !!i.icon && !i.iconOnly);
  const pinWidth = equalWidth && !fit && !(labelsOffScreen && size !== "lg");
  // A strip can only drop its labels where they are on screen and every
  // segment has a glyph to show instead.
  const canSqueeze = labelModeForStrip === "textGlyph" && items.every((i) => !!i.icon);

  const many = props.select === "many";
  const chosen = props.select === "many" ? props.active : null;
  const only = props.select === "many" ? null : props.active;
  const { onChange } = props;
  const manual = activation === "manual";
  const auto = !many && !manual;

  const strip = useRef<HTMLDivElement>(null);
  const perTab = hue && hueOffset !== undefined;
  const counted = hue && !perTab;
  useLayoutEffect(() => {
    if (counted && strip.current) return countSelector(strip.current);
  }, [counted]);

  // How the segments share the strip's one row, from segmentFit. It needs
  // each label's one-line width, which only the DOM knows. Measured again when
  // the box or a segment resizes: a late web font changes what a label needs.
  // Labels dropped for glyphs and segments hidden behind the dropdown are put
  // back for the reading, so a strip sees when they fit again, and both forms
  // read the same room.
  //
  // itemsKey stands in for `items` in the deps. Callers rebuild the array on
  // every render, and measuring each time would be wasted work.
  //
  // A segment that turns disabled with a tip is mounted afresh inside the
  // tip's wrapper, so the segments are looked up on every measure, and the
  // watch moves to the new ones through disabledKey. A detached segment has
  // no computed width, and measuring it would drop the pinned width.
  const itemsKey = items.map((it) => it.label).join("\n");
  const disabledKey = items.map((it) => (disabled || it.disabled ? "1" : "0")).join("");
  const [layout, setLayout] = useState<SelectorLayout | null>(null);
  useLayoutEffect(() => {
    const el = strip.current!;
    const segments = () => Array.from(el.querySelectorAll<HTMLElement>("[data-sel-id]"));
    let last: SelectorLayout | null = null;
    const measure = () => {
      const segs = segments();
      // A hidden box measures nothing, so it is laid out once it shows.
      if (segs.length === 0 || el.getClientRects().length === 0) return;
      const hidden = Array.from(el.querySelectorAll("[data-sel-label].sr-only"));
      for (const l of hidden) l.classList.remove("sr-only");
      const asList = el.hasAttribute("data-listed");
      el.removeAttribute("data-listed");
      // A hugging track is only as wide as its segments, and a box sized to
      // its content only as wide as the track; given the whole box and
      // wanting the whole screen for the reading, the track shows the room it
      // could take.
      const { width, minWidth, containIntrinsicInlineSize } = el.style;
      Object.assign(el.style, { width: "100%", minWidth: "0", containIntrinsicInlineSize: WHOLE_ROOM });
      const oneLine = segmentWidths(segs);
      const own = getComputedStyle(el);
      const inset = parseFloat(own.paddingLeft) + parseFloat(own.paddingRight);
      const room = el.clientWidth - inset;
      const gap = parseFloat(own.columnGap) || 0;
      Object.assign(el.style, { width, minWidth, containIntrinsicInlineSize });
      for (const l of hidden) l.classList.add("sr-only");
      if (asList) el.setAttribute("data-listed", "");
      // A box sized by its content leaves the track no room, as the labels do
      // not size the track. The row then takes all the room it asks for, and a
      // hugging track hands that width to the box.
      const open = room > 0 ? room : Infinity;
      const count = segs.length;
      const pinned = pinWidth ? pinnedWidth(Math.max(...oneLine), count, open, gap) : 0;
      const even = pinned || (fit && room > 0 ? Math.floor((room - gap * (count - 1)) / count) : null);
      const fits = segmentFit(open, even, oneLine, gap, canSqueeze, !many);
      const segmentsWidth =
        fits.fit === "even" ? (even ?? 0) * count : fits.fit === "content" ? oneLine.reduce((sum, w) => sum + w, 0) : 0;
      // A pixel over, so rounding cannot leave the last segment short of room.
      const row = segmentsWidth && segmentsWidth + gap * (count - 1) + 1;
      const next: SelectorLayout = { ...fits, pinned, row, hug: row && row + inset };
      // What the labels need side by side, for the row the strip stands in.
      el.dataset.stripRoom = String(Math.ceil(oneLine.reduce((sum, w) => sum + w, inset + gap * (count - 1) + 1)));
      if (sameLayout(last, next)) return;
      last = next;
      setLayout(next);
    };
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(el);
    if (el.parentElement) watch.observe(el.parentElement);
    for (const seg of segments()) watch.observe(seg);
    void document.fonts?.ready.then(measure);
    return () => watch.disconnect();
  }, [pinWidth, fit, canSqueeze, many, itemsKey, disabledKey, size, labelModeForStrip]);

  const flex = selectorFlex({ layout, inline: hugs, fit });
  const listed = layout?.fit === "list";

  const isOn = (id: string) => (chosen ? chosen.has(id) : only === id);
  const isItemDisabled = (item: SelectorItem) => disabled || !!item.disabled;

  const disabledFlags = items.map(isItemDisabled);
  const activeIdx = items.findIndex((it) => isOn(it.id));
  const roved = rovedIndex(disabledFlags, activeIdx);

  function segNodes(): HTMLElement[] {
    return Array.from(
      strip.current?.querySelectorAll<HTMLElement>(
        "[data-sel-id]:not(:disabled)",
      ) ?? [],
    );
  }

  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    // The dropdown's keys reach the track through its portal too.
    if (listed || !NAV_KEYS.includes(e.key)) return;
    const nodes = segNodes();
    if (nodes.length === 0) return;

    // Read the direction off the strip, so dir="rtl" works without a prop.
    const rtl = strip.current
      ? getComputedStyle(strip.current).direction === "rtl"
      : false;
    const here = nodes.indexOf(document.activeElement as HTMLElement);
    const next = nextFocusIndex(
      e.key as SelectorNavKey,
      here,
      nodes.length,
      rtl,
    );
    if (next < 0) return;

    e.preventDefault();
    const node = nodes[next];
    node?.focus();
    const id = node?.getAttribute("data-sel-id");
    if (auto && id) onChange(id);
  }

  return (
    <div
      ref={strip}
      role={listed ? undefined : many ? "group" : manual ? "radiogroup" : "tablist"}
      aria-label={listed ? undefined : label}
      aria-orientation={listed ? undefined : "horizontal"}
      data-new={newId}
      data-sel={variant}
      data-listed={listed ? "" : undefined}
      onKeyDown={onKeyDown}
      // The "well" groove is surface3 to stand out from both parents it sits
      // on, a Card (surface) and a CadenceBuilder well (surface2), and 0.2rem is
      // the thinnest ring that still reads as a groove. The track keeps to one
      // row, and its labels do not size it (`contain: inline-size`): a row that
      // does not fit gives way inside its box, where a grid or flex parent
      // would otherwise grow to hold it and the strip would never see that it
      // ran out of room. `min-w-0` lets a flex parent shrink it below the
      // width it asks for (selectorFlex), which then reads as less room. A
      // hugging track takes its width from selectorFlex too; `self-start`
      // would hug, but it top-aligns the strip in rows that centre a label
      // beside it. Behind the dropdown the segments and the groove go, and
      // the measuring lifts data-listed to read them as the strip shows them.
      className={[
        "flex flex-nowrap items-center [contain:inline-size] w-full min-w-0",
        "data-listed:[&>:not([data-sel-list])]:hidden",
        hugs ? "max-w-full" : "",
        well
          ? "gap-[0.2rem] rounded-pill bg-stone-surface3 p-[0.2rem] data-listed:bg-transparent data-listed:p-0"
          : "gap-1",
        className,
      ]
        .filter(Boolean)
        .join(" ")}
      style={flex.track as CSSProperties}
    >
      {items.map((item, i) => {
        const on = isOn(item.id);
        const itemDisabled = disabledFlags[i];
        const cls = [
          "inline-flex min-w-0 max-w-full items-center justify-center font-medium",
          // Well segments are rounded too, so the selected pill follows the
          // shape setting along with the groove.
          well
            ? "rounded-pill [transition:background-color_120ms_ease]"
            : "rounded-pill transition-colors",
          "disabled:text-off disabled:cursor-not-allowed",
          // A tab tints its glyph with its hue at rest. An iconOnly segment is
          // all glyph, and on an icon-only badge only the fill takes the colour
          // (design-language.md), so it skips the tint, as does every segment
          // of a selector that sets a value.
          hue ? (perTab && !item.iconOnly ? "glim-hue glim-hue-icon" : "glim-hue") : "",
          on
            ? "glim-active bg-accent text-accentContrast"
            : // Idle well segments are transparent, which puts
              // text-stone-textSub on surface3 at 4.57:1 in dark mode, just
              // above WCAG AA. A deeper groove needs a lighter text token.
              well
              ? "bg-transparent text-stone-textSub hover:bg-hover hover:text-stone-text"
              : "bg-stone-surface2 text-stone-textSub hover:bg-hover hover:text-stone-text",
          // No gap while a reactive segment is closed: the collapsed label is
          // still a flex item, so the gap would push the glyph off centre. The
          // label brings its own margin when it opens.
          reactiveStrip ? "gap-0" : SIZE[size].gap,
          SIZE[size].text,
          // An unpinned iconOnly segment is the 32px square of Badge's
          // size="icon"; Selector does not render through Badge, so the two
          // sizes have to be kept in step by hand.
          well && equalWidth
            ? buttonHeight
              ? `text-center px-3 glim-seg-btn ${WELL_TOUCH}`
              : `text-center h-[var(--badge-md)] ${SIZE[size].padding} ${WELL_TOUCH}`
            : equalWidth
              ? `text-center ${segmentPadding(size, !!item.icon, buttonHeight, well)}`
              : item.iconOnly
                ? "h-8 w-8 p-0"
                : segmentPadding(size, !!item.icon, buttonHeight, well),
        ]
          .filter(Boolean)
          .join(" ");

        return (
          <SelectorTab
            key={item.id}
            item={item}
            axis={labelAxis}
            kind={many ? "toggle" : manual ? "radio" : "tab"}
            on={on}
            disabled={itemDisabled}
            roved={i === roved}
            className={cls}
            style={perTab ? (hueVars(i + hueOffset) as CSSProperties) : undefined}
            flex={flex.segment as CSSProperties}
            squeezed={layout?.fit === "squeezed"}
            cut={!!layout?.cut[i]}
            listed={listed}
            panelId={panelId}
            onSelect={() => {
              if (!itemDisabled) onChange(item.id);
            }}
          />
        );
      })}
      {listed && (
        <div data-sel-list className="min-w-0 flex-1">
          <SelectField
            value={only ?? ""}
            onChange={onChange}
            options={items.map((item, i) => ({ value: item.id, label: item.label, glyph: item.icon, disabled: disabledFlags[i] }))}
            label={label}
            disabled={disabledFlags.every(Boolean)}
            wrap
            className="w-full rounded-control bg-stone-surface2 px-3 py-1.5 text-sm text-stone-text glim-field-focus"
          />
        </div>
      )}
    </div>
  );
}
