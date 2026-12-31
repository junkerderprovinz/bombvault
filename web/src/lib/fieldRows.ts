// The fields and selectors of a card or a window share one width beside their
// labels, and once one of them has no room there they all go under their labels
// at full width (rule 35 of GlimStone's design language). GlimStone's own
// watchRowStack does the same for rows that hold its fields directly; a
// SettingRow keeps its control in a box of its own and may sit in any list of
// the card, so its rows are read here.

const CONTROL = "[data-row-control]";
const SCOPE = '.glim-card, .glim-panel, [role="dialog"]';
const TEXT = 'input:not([type="file"], [type="range"], [type="color"], [type="number"], [type="hidden"]), textarea';
const FIELD = `${TEXT}, input[type="number"], [aria-haspopup="listbox"], .glim-select-trigger, .glim-plan-btn`;
/** A field with its unit, or several inputs that read as one value. */
const JOINED = ".glim-unit, .glim-rate, .glim-time, .glim-date";

/** What a text field asks for, and how far it gives way, in rem. */
const TEXT_WANT_REM = 16;
const TEXT_LEAST_REM = 10;
/** The room a note under a label keeps beside the control, in rem. */
const NOTE_REM = 14;

interface Read {
  row: HTMLElement;
  /** The room beside the label. */
  space: number;
  /** The width the control would like. */
  want: number;
  /** The width the control cannot go below. */
  need: number;
  /** One field, which takes the width the card's fields share. */
  shares: boolean;
}

/** The width of the box every field of the rows takes, or null when they stack. */
export function sharedWidth(rows: Pick<Read, "space" | "want" | "need" | "shares">[]): number | null {
  const sharing = rows.filter((r) => r.shares);
  const room = Math.min(...sharing.map((r) => r.space));
  const width = Math.max(0, ...sharing.map((r) => r.need), Math.min(room, Math.max(0, ...sharing.map((r) => r.want))));
  return rows.some((r) => (r.shares ? width : r.need) > r.space) ? null : width;
}

const widthOf = (el: Element) => Math.ceil(parseFloat(getComputedStyle(el).width) || 0);

/**
 * The fields a row's control holds, a value of several inputs counted once.
 * What a selector opens, its dropdown or the PayPal window's free amount,
 * belongs to the selector.
 */
function fieldsOf(control: HTMLElement): HTMLElement[] {
  const own = [...control.querySelectorAll<HTMLElement>(FIELD)].filter(
    (f) => f.closest(CONTROL) === control && !f.closest("[data-strip-room], .glim-give-free"),
  );
  return [...new Set(own.map((f) => f.closest<HTMLElement>(JOINED) ?? f))];
}

/** Lets a field and each box around it, up to the control, take the control's width. */
function fill(control: HTMLElement, field: HTMLElement) {
  for (let el: HTMLElement = field; el !== control; el = el.parentElement!) {
    const box = getComputedStyle(el.parentElement!);
    const inLine = box.display.endsWith("flex") && box.flexDirection.startsWith("row");
    el.dataset.rowFill = inLine ? "line" : "box";
  }
}

function readRow(row: HTMLElement, control: HTMLElement, rem: number): Read | null {
  const fields = fieldsOf(control);
  const strip = control.querySelector<HTMLElement>("[data-strip-room]");
  if (!fields.length && !strip) return null;
  const label = row.firstElementChild as HTMLElement;
  const style = getComputedStyle(row);
  const inner = row.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
  const name = Math.max(widthOf(label), label.querySelector(":scope > [data-row-note]") ? NOTE_REM * rem : 0);
  const space = inner - name - (parseFloat(style.columnGap) || 0);
  if (!fields.length) {
    const need = Number(strip!.dataset.stripRoom);
    return { row, space, want: need, need, shares: false };
  }
  const natural = widthOf(control);
  if (fields.length > 1) return { row, space, want: natural, need: natural, shares: false };
  const field = fields[0];
  const own = widthOf(field);
  const beside = natural - own;
  const text = field.matches(TEXT);
  return {
    row,
    space,
    want: beside + (text ? Math.max(own, TEXT_WANT_REM * rem) : own),
    need: beside + (text ? Math.min(own, TEXT_LEAST_REM * rem) : own),
    shares: true,
  };
}

/** Lays out the rows of one card together. */
function layOut(rows: Iterable<HTMLElement>) {
  const shown: { row: HTMLElement; control: HTMLElement }[] = [];
  for (const row of rows) {
    const control = row.lastElementChild as HTMLElement | null;
    // A form with a label column of its own already lines its fields up.
    if (!control?.matches(CONTROL) || !row.clientWidth || row.closest(".glim-form-rows")) continue;
    if ("rowCompact" in row.dataset) continue;
    shown.push({ row, control });
  }
  const rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  for (const { row, control } of shown) {
    delete row.dataset.stacked;
    delete control.dataset.shared;
    control.style.removeProperty("width");
    for (const el of control.querySelectorAll<HTMLElement>("[data-row-fill]")) delete el.dataset.rowFill;
    row.dataset.reading = "";
  }
  const read = shown.map(({ row, control }) => readRow(row, control, rem));
  for (const { row } of shown) delete row.dataset.reading;

  const taking = read.filter((r) => r !== null);
  if (!taking.length) return;
  const width = sharedWidth(taking);
  shown.forEach(({ row, control }, i) => {
    const r = read[i];
    if (!r) return;
    if (width === null) row.dataset.stacked = "";
    else if (r.shares) {
      control.dataset.shared = "";
      control.style.width = `${width}px`;
    }
    if (width === null || r.shares) for (const field of fieldsOf(control)) fill(control, field);
  });
}

interface Card {
  add(row: HTMLElement): void;
  drop(row: HTMLElement): void;
}

const cards = new WeakMap<Element, Card>();

function watchCard(scope: Element): Card {
  const rows = new Set<HTMLElement>();
  let queued = false;
  const queue = () => {
    if (queued) return;
    queued = true;
    // Rows that mount together are laid out once, before the next paint.
    queueMicrotask(() => {
      queued = false;
      layOut(rows);
    });
  };
  let width = 0;
  // Stacked rows are taller, which is no reason to read them again.
  const sizes = new ResizeObserver(() => {
    if (scope.clientWidth === width) return;
    width = scope.clientWidth;
    layOut(rows);
  });
  const words = new MutationObserver(queue);
  sizes.observe(scope);
  void document.fonts?.ready.then(queue);
  return {
    add(row) {
      rows.add(row);
      words.observe(row, { childList: true, characterData: true, subtree: true, attributeFilter: ["data-strip-room"] });
      queue();
    },
    drop(row) {
      rows.delete(row);
      queue();
      if (rows.size) return;
      sizes.disconnect();
      words.disconnect();
      cards.delete(scope);
    },
  };
}

/** Watches a row with the other rows of its card or window. Returns the teardown. */
export function watchFieldRow(row: HTMLElement): () => void {
  const scope = row.closest(SCOPE) ?? row.parentElement!;
  let card = cards.get(scope);
  if (!card) cards.set(scope, (card = watchCard(scope)));
  card.add(row);
  return () => card.drop(row);
}
