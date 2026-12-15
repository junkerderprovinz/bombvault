// @vitest-environment jsdom
// Selector behaviour that needs a DOM: focus movement, clicks, the roving
// tabindex and the hue classes. The pure navigation math is tested in
// Selector.test.ts.
//
// The component reads direction with getComputedStyle. jsdom does not apply
// the UA rule that maps dir="rtl" to direction: rtl, so the RTL tests set
// direction inline on the strip; the dir attribute path is only checked in a
// browser.
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Selector, MAX_PINNED_WIDTH, MIN_PINNED_WIDTH, selectorTabId, type SelectorItem } from "./Selector";
import { settle } from "./selectField.testsupport";
import { RAINBOW_OFF, applyRainbow } from "../lib/appearance";
import { setLabelMode } from "../lib/controls";

const ITEMS: SelectorItem[] = [
  { id: "a", label: "Alpha" },
  { id: "b", label: "Beta" },
  { id: "c", label: "Gamma" },
];

beforeEach(() => {
  applyRainbow(RAINBOW_OFF);
});

afterEach(() => {
  cleanup();
});

// Selector is stateless, so this wrapper owns active the way a real call site
// does.
function OneOfThree({ onChangeSpy, initial = "a" }: { onChangeSpy?: (id: string) => void; initial?: string }) {
  const [active, setActive] = useState(initial);
  return (
    <Selector
      items={ITEMS}
      label="Test strip"
      select="one"
      active={active}
      onChange={(id) => {
        setActive(id);
        onChangeSpy?.(id);
      }}
    />
  );
}

describe("Selector click wiring", () => {
  it("calls onChange with the clicked item's id", () => {
    const spy = vi.fn();
    render(<OneOfThree onChangeSpy={spy} />);
    fireEvent.click(screen.getByRole("tab", { name: "Beta" }));
    expect(spy).toHaveBeenCalledWith("b");
  });

  it("never calls onChange for a disabled item's click", () => {
    const spy = vi.fn();
    render(
      <Selector
        items={[{ id: "a", label: "Alpha" }, { id: "b", label: "Beta", disabled: true }]}
        label="Test strip"
        active="a"
        onChange={spy}
      />
    );
    fireEvent.click(screen.getByRole("tab", { name: "Beta" }));
    expect(spy).not.toHaveBeenCalled();
  });
});

describe("Selector roving tabindex", () => {
  it("only the active item is a tab stop (tabIndex 0); the rest are -1", () => {
    render(<OneOfThree initial="b" />);
    // jest-dom is not installed, so read the property directly.
    expect((screen.getByRole("tab", { name: "Alpha" }) as HTMLElement).tabIndex).toBe(-1);
    expect((screen.getByRole("tab", { name: "Beta" }) as HTMLElement).tabIndex).toBe(0);
    expect((screen.getByRole("tab", { name: "Gamma" }) as HTMLElement).tabIndex).toBe(-1);
  });

  it("moving focus with the keyboard shifts the roving tab stop to the newly-selected item", () => {
    render(<OneOfThree />);
    const alpha = screen.getByRole("tab", { name: "Alpha" });
    alpha.focus();
    fireEvent.keyDown(screen.getByRole("tablist"), { key: "ArrowRight" });
    expect((screen.getByRole("tab", { name: "Beta" }) as HTMLElement).tabIndex).toBe(0);
    expect((screen.getByRole("tab", { name: "Alpha" }) as HTMLElement).tabIndex).toBe(-1);
  });
});

describe("Selector keyboard navigation, LTR", () => {
  it("ArrowRight moves focus to the next item and selects it (select=\"one\" activates on move)", () => {
    const spy = vi.fn();
    render(<OneOfThree onChangeSpy={spy} />);
    screen.getByRole("tab", { name: "Alpha" }).focus();
    fireEvent.keyDown(screen.getByRole("tablist"), { key: "ArrowRight" });
    expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Beta" }));
    expect(spy).toHaveBeenCalledWith("b");
  });

  it("ArrowLeft wraps from the first item to the last", () => {
    render(<OneOfThree />);
    screen.getByRole("tab", { name: "Alpha" }).focus();
    fireEvent.keyDown(screen.getByRole("tablist"), { key: "ArrowLeft" });
    expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Gamma" }));
  });

  it("End jumps straight to the last item", () => {
    render(<OneOfThree />);
    screen.getByRole("tab", { name: "Alpha" }).focus();
    fireEvent.keyDown(screen.getByRole("tablist"), { key: "End" });
    expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Gamma" }));
  });

  it("Home jumps straight back to the first item", () => {
    render(<OneOfThree initial="c" />);
    screen.getByRole("tab", { name: "Gamma" }).focus();
    fireEvent.keyDown(screen.getByRole("tablist"), { key: "Home" });
    expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Alpha" }));
  });

  it("skips a disabled item when stepping past it", () => {
    const spy = vi.fn();
    render(
      <Selector
        items={[
          { id: "a", label: "Alpha" },
          { id: "b", label: "Beta", disabled: true },
          { id: "c", label: "Gamma" },
        ]}
        label="Test strip"
        active="a"
        onChange={spy}
      />
    );
    screen.getByRole("tab", { name: "Alpha" }).focus();
    fireEvent.keyDown(screen.getByRole("tablist"), { key: "ArrowRight" });
    expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Gamma" }));
    expect(spy).toHaveBeenCalledWith("c");
  });
});

describe("Selector keyboard navigation, RTL", () => {
  // See the file header for why direction is set inline.
  function renderRtl(spy?: (id: string) => void) {
    const utils = render(<OneOfThree onChangeSpy={spy} />);
    const list = screen.getByRole("tablist");
    list.style.direction = "rtl";
    return utils;
  }

  it("ArrowRight moves backward to the previous item under RTL", () => {
    renderRtl();
    screen.getByRole("tab", { name: "Beta" }).focus();
    fireEvent.keyDown(screen.getByRole("tablist"), { key: "ArrowRight" });
    expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Alpha" }));
  });

  it("ArrowLeft moves forward to the next item under RTL", () => {
    renderRtl();
    screen.getByRole("tab", { name: "Beta" }).focus();
    fireEvent.keyDown(screen.getByRole("tablist"), { key: "ArrowLeft" });
    expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Gamma" }));
  });

  it("End still jumps to the last DOM item under RTL", () => {
    renderRtl();
    screen.getByRole("tab", { name: "Beta" }).focus();
    fireEvent.keyDown(screen.getByRole("tablist"), { key: "End" });
    expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Gamma" }));
  });
});

describe("Selector select=\"many\"", () => {
  function ManySelector({ onChangeSpy }: { onChangeSpy: (id: string) => void }) {
    const [active, setActive] = useState<ReadonlySet<string>>(new Set(["a"]));
    return (
      <Selector
        items={ITEMS}
        label="Toggle strip"
        select="many"
        active={active}
        onChange={(id) => {
          const next = new Set(active);
          if (next.has(id)) next.delete(id);
          else next.add(id);
          setActive(next);
          onChangeSpy(id);
        }}
      />
    );
  }

  it("renders role=\"group\", not role=\"tablist\"", () => {
    render(<ManySelector onChangeSpy={vi.fn()} />);
    expect(screen.queryByRole("tablist")).toBeNull();
    expect(screen.getByRole("group", { name: "Toggle strip" })).toBeTruthy();
  });

  it("clicking toggles membership via onChange", () => {
    const spy = vi.fn();
    render(<ManySelector onChangeSpy={spy} />);
    fireEvent.click(screen.getByRole("button", { name: "Beta" }));
    expect(spy).toHaveBeenCalledWith("b");
  });

  it("arrow keys move focus without toggling", () => {
    const spy = vi.fn();
    render(<ManySelector onChangeSpy={spy} />);
    screen.getByRole("button", { name: "Alpha" }).focus();
    fireEvent.keyDown(screen.getByRole("group"), { key: "ArrowRight" });
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Beta" }));
    expect(spy).not.toHaveBeenCalled();
  });
});

describe("Selector hue opt-out", () => {
  it("hue=true (default) colours the strip as one and tints no idle glyph", async () => {
    render(<OneOfThree />);
    await act(async () => {});
    const tab = screen.getByRole("tab", { name: "Alpha" });
    expect(tab.className).toContain("glim-hue");
    expect(tab.className).not.toContain("glim-hue-icon");
    expect(tab.style.getPropertyValue("--item-hue")).toBe("");
    expect(screen.getByRole("tablist").style.getPropertyValue("--item-hue")).not.toBe("");
  });

  it("hue=false carries neither class nor a colour, even while rainbow is globally on", async () => {
    applyRainbow({ on: true });
    render(
      <Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} hue={false} />
    );
    await act(async () => {});
    const tab = screen.getByRole("tab", { name: "Alpha" });
    expect(tab.className).not.toContain("glim-hue");
    expect(screen.getByRole("tablist").style.getPropertyValue("--item-hue")).toBe("");
  });
});

describe("Selector under a coarse pointer", () => {
  const mixed = [ITEMS[0], { id: "g", label: "Glyph", icon: <svg /> }];

  it("grows every segment of a well to the key height, text and glyph alike", () => {
    render(<Selector items={mixed} label="Test strip" active="a" onChange={() => {}} />);
    for (const name of ["Alpha", "Glyph"]) {
      const cls = screen.getByRole("tab", { name }).className.split(/\s+/);
      expect(cls).toContain("pointer-coarse:min-h-(--btn-h-key)");
      expect(cls).not.toContain("pointer-coarse:min-h-(--btn-h)");
    }
  });

  it("grows a chip's text segment to the button height, which its glyph segment has already", () => {
    render(<Selector items={mixed} label="Test strip" active="a" onChange={() => {}} variant="chip" />);
    expect(screen.getByRole("tab", { name: "Alpha" }).className.split(/\s+/)).toContain("pointer-coarse:min-h-(--btn-h)");
    const glyph = screen.getByRole("tab", { name: "Glyph" }).className;
    expect(glyph).toContain("glim-seg-btn");
    expect(glyph).not.toContain("pointer-coarse:min-h");
  });
});

describe("Selector as a big well beside a button", () => {
  const routes = [ITEMS[0], { id: "g", label: "Glyph", icon: <svg /> }];

  it("takes the button height instead of the page-level one", () => {
    render(<Selector items={routes} label="Test strip" active="a" onChange={() => {}} size="lg" equalWidth inline buttonHeight />);
    for (const name of ["Alpha", "Glyph"]) {
      const seg = screen.getByRole("tab", { name }).className.split(/\s+/);
      expect(seg).toContain("glim-seg-btn");
      expect(seg).not.toContain("glim-seg");
    }
  });

  it("keeps the page-level height without it", () => {
    render(<Selector items={routes} label="Test strip" active="a" onChange={() => {}} size="lg" equalWidth inline />);
    expect(screen.getByRole("tab", { name: "Alpha" }).className.split(/\s+/)).toContain("glim-seg");
  });
});

// jsdom lays nothing out, so the room and each segment's one-line width are
// stubbed: the track, the box that contains its inline size, reports the room
// as its clientWidth, and a segment measured at max-content reports its entry
// in `widths`. `room` is read on every call, so a test can change it and fire
// a resize.
function layOut(room: number | (() => number), widths: Record<string, number>) {
  const roomNow = typeof room === "number" ? () => room : room;
  const clientWidth = Object.getOwnPropertyDescriptor(Element.prototype, "clientWidth")!;
  Object.defineProperty(Element.prototype, "clientWidth", {
    configurable: true,
    get(this: Element) {
      return this.classList.contains("[contain:inline-size]") ? roomNow() : 0;
    },
  });
  const clientRects = Object.getOwnPropertyDescriptor(Element.prototype, "getClientRects")!;
  Object.defineProperty(Element.prototype, "getClientRects", {
    configurable: true,
    value: () => [{}],
  });
  const computed = window.getComputedStyle;
  const spy = vi.spyOn(window, "getComputedStyle").mockImplementation((el: Element) => {
    const style = computed(el);
    const id = el.getAttribute("data-sel-id") ?? el.querySelector("[data-sel-id]")?.getAttribute("data-sel-id");
    const w = id ? widths[id] : undefined;
    const overrides: Record<string, string> = {
      paddingLeft: "0px",
      paddingRight: "0px",
      columnGap: "3.2px",
    };
    if (w !== undefined && (el as HTMLElement).style.width === "max-content") overrides.width = `${w}px`;
    // A browser computes no style for a node outside the document.
    if (!el.isConnected) overrides.width = "";
    return new Proxy(style, {
      get: (target, key: string) => (key in overrides ? overrides[key] : Reflect.get(target, key)),
    });
  });
  return () => {
    Object.defineProperty(Element.prototype, "clientWidth", clientWidth);
    Object.defineProperty(Element.prototype, "getClientRects", clientRects);
    spy.mockRestore();
  };
}

/** Stands in for ResizeObserver, so a test can fire a resize by hand. */
function watchResizes() {
  const observers: Array<() => void> = [];
  const native = window.ResizeObserver;
  window.ResizeObserver = class {
    constructor(callback: () => void) {
      observers.push(callback);
    }
    observe() {}
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver;
  return {
    resize: () => act(() => observers.forEach((callback) => callback())),
    restore: () => {
      window.ResizeObserver = native;
    },
  };
}

const oneLine = (...ws: number[]) => Object.fromEntries(ws.map((w, i) => [ITEMS[i]?.id ?? `x${i}`, w]));

const seg = (id: string) => document.querySelector(`[data-sel-id="${id}"]`) as HTMLElement;

const classes = (el: Element) => el.className.split(/\s+/);

const labelOf = (id: string) => seg(id).querySelector("[data-sel-label]")!;

// seg(), not getByRole(..., {name}), while layOut is in force: the
// accessible-name lookup calls getComputedStyle().getPropertyValue(), a method
// the stub's proxy does not implement.
const bubbleOn = (id: string) => {
  fireEvent.mouseEnter(seg(id));
  return document.querySelector(".glim-bubble")?.textContent;
};

describe("Selector on one row", () => {
  const GLYPHS: SelectorItem[] = ITEMS.map((item) => ({ ...item, icon: <svg /> }));

  it("hugs a strip whose labels fit, ending the track where its segments do", () => {
    const restore = layOut(400, oneLine(90, 106, 64));
    try {
      render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} inline />);
      for (const id of ["a", "b", "c"]) expect(seg(id).style.flex).toBe("1 0 auto");
      // The labels, two gaps and a pixel against rounding.
      expect(parseFloat(screen.getByRole("tablist").style.width)).toBeCloseTo(90 + 106 + 64 + 2 * 3.2 + 1);
    } finally {
      restore();
    }
  });

  it("cuts the long labels of a strip of many short in even shares of the box, the whole label in the bubble", () => {
    const restore = layOut(230, oneLine(90, 106, 64));
    try {
      render(<Selector items={ITEMS} label="Test strip" select="many" active={new Set(["a"])} onChange={() => {}} inline />);
      expect(screen.getByRole("group").style.width).toBe("100%");
      for (const id of ["a", "b", "c"]) {
        expect(seg(id).style.flex).toBe("1 1 0px");
        expect(labelOf(id).className).toContain("truncate");
      }
      // An even share is (230 - 2 * 3.2) / 3, about 74.5px.
      expect(bubbleOn("b")).toBe("Beta");
    } finally {
      restore();
    }
  });

  it("gives a label that still fits its share no bubble of its own", () => {
    const restore = layOut(230, oneLine(90, 106, 64));
    try {
      render(<Selector items={ITEMS} label="Test strip" select="many" active={new Set(["a"])} onChange={() => {}} inline />);
      expect(bubbleOn("c")).toBeUndefined();
    } finally {
      restore();
    }
  });

  it("drops the labels of a big well beside a button to its glyphs when they do not fit", () => {
    // The relay card on a phone: three page-level segments with glyphs.
    const restore = layOut(300, oneLine(140, 150, 160));
    try {
      render(
        <Selector
          items={GLYPHS}
          label="Test strip"
          select="one"
          activation="manual"
          active="a"
          onChange={() => {}}
          size="lg"
          equalWidth
          inline
          buttonHeight
        />,
      );
      expect(screen.getByRole("radiogroup").style.width).toBe("100%");
      for (const id of ["a", "b", "c"]) {
        expect(labelOf(id).className).toContain("sr-only");
        expect(seg(id).style.flex).toBe("1 1 0px");
      }
      expect(bubbleOn("a")).toBe("Alpha");
    } finally {
      restore();
    }
  });

  it("keeps two text options on one row by their labels where pinning them would not fit", () => {
    // The anomalies filter on a phone: "Open" and "Closed in the last 30 days".
    const restore = layOut(358, { open: 60, closed: 200 });
    try {
      render(
        <Selector
          items={[
            { id: "open", label: "Open" },
            { id: "closed", label: "Closed in the last 30 days" },
          ]}
          label="Test strip"
          active="open"
          onChange={() => {}}
          equalWidth
          inline
        />,
      );
      for (const id of ["open", "closed"]) {
        expect(seg(id).style.flex).toBe("1 0 auto");
        expect(labelOf(id).className).toContain("truncate");
      }
      expect(parseFloat(screen.getByRole("tablist").style.width)).toBeCloseTo(260 + 3.2 + 1);
      expect(bubbleOn("closed")).toBeUndefined();
    } finally {
      restore();
    }
  });

  it("brings the labels back once the row has room for them again", () => {
    let room = 300;
    const restore = layOut(() => room, oneLine(140, 150, 160));
    const watch = watchResizes();
    try {
      render(<Selector items={GLYPHS} label="Test strip" active="a" onChange={() => {}} />);
      expect(labelOf("a").className).toContain("sr-only");
      room = 900;
      watch.resize();
      expect(labelOf("a").className).not.toContain("sr-only");
    } finally {
      watch.restore();
      restore();
    }
  });

  it("turns a strip in text mode into the dropdown rather than dropping its labels for glyphs", () => {
    setLabelMode("buttons", "text");
    const restore = layOut(300, oneLine(140, 150, 160));
    try {
      render(<Selector items={GLYPHS} label="Test strip" active="a" onChange={() => {}} />);
      expect(labelOf("a").className).not.toContain("sr-only");
      expect(document.querySelector("[data-sel-list] [role='combobox']")).not.toBeNull();
    } finally {
      restore();
      setLabelMode("buttons", "textGlyph");
    }
  });
});

describe("Selector as a dropdown", () => {
  // The role dialog's place picker on a 320px phone.
  const PLACES: SelectorItem[] = [
    { id: "rest", label: "Empfangsserver von Schwiegereltern Tower Gmunden Keller" },
    { id: "share", label: "Freigabe" },
  ];
  const WIDTHS = { rest: 330, share: 80 };

  function Places({
    onChangeSpy,
    disabled = false,
    activation = "manual",
    panelId,
  }: {
    onChangeSpy?: (id: string) => void;
    disabled?: boolean;
    activation?: "auto" | "manual";
    panelId?: string;
  }) {
    const [place, setPlace] = useState("rest");
    return (
      <Selector
        items={PLACES}
        label="Ablageort"
        select="one"
        activation={activation}
        inline
        active={place}
        onChange={(id) => {
          setPlace(id);
          onChangeSpy?.(id);
        }}
        disabled={disabled}
        panelId={panelId}
      />
    );
  }

  // The label the trigger shows; the others are stacked under it, invisible,
  // so the trigger is as wide as the widest.
  const shownValue = (trigger: Element) =>
    [...trigger.querySelectorAll("span.row-start-1")].find((s) => !s.className.includes("invisible"))?.textContent;

  it("turns a strip of one into the dropdown under the strip's name once its labels do not fit", async () => {
    const restore = layOut(240, WIDTHS);
    render(<Places />);
    restore();
    await settle();
    expect(screen.queryByRole("radiogroup")).toBeNull();
    expect(screen.queryAllByRole("radio")).toHaveLength(0);
    const trigger = screen.getByRole("combobox", { name: "Ablageort" });
    expect(shownValue(trigger)).toBe("Empfangsserver von Schwiegereltern Tower Gmunden Keller");
  });

  it("lists every label whole and chooses as a segment does", async () => {
    const spy = vi.fn();
    const restore = layOut(240, WIDTHS);
    render(<Places onChangeSpy={spy} />);
    restore();
    await settle();
    const trigger = screen.getByRole("combobox", { name: "Ablageort" });
    await settle(() => fireEvent.click(trigger));
    const options = screen.getAllByRole("option").map((o) => o.textContent);
    expect(options).toEqual(["Empfangsserver von Schwiegereltern Tower Gmunden Keller", "Freigabe"]);
    for (const label of screen.getByRole("listbox").querySelectorAll("span")) expect(label.className).not.toContain("truncate");
    await settle(() => fireEvent.click(screen.getByRole("option", { name: "Freigabe" })));
    expect(spy).toHaveBeenCalledWith("share");
    expect(shownValue(trigger)).toBe("Freigabe");
  });

  it("keeps the segments out of sight, out of the tab order and away from a screen reader", () => {
    const restore = layOut(240, WIDTHS);
    try {
      render(<Places />);
      const track = seg("rest").parentElement!;
      expect(track.hasAttribute("data-listed")).toBe(true);
      expect(track.getAttribute("role")).toBeNull();
      expect(track.getAttribute("aria-label")).toBeNull();
      for (const id of ["rest", "share"]) {
        expect(seg(id).getAttribute("aria-hidden")).toBe("true");
        expect(seg(id).tabIndex).toBe(-1);
      }
    } finally {
      restore();
    }
  });

  it("stays a dropdown while the row has no room and comes back as segments once it has", () => {
    let room = 240;
    const restore = layOut(() => room, WIDTHS);
    const watch = watchResizes();
    try {
      render(<Places />);
      const combobox = () => document.querySelector("[role='combobox']");
      expect(combobox()).not.toBeNull();
      watch.resize();
      expect(combobox()).not.toBeNull();
      room = 600;
      watch.resize();
      expect(combobox()).toBeNull();
      expect(document.querySelector("[role='radiogroup']")).not.toBeNull();
      expect(seg("rest").getAttribute("aria-hidden")).toBeNull();
      expect(seg("rest").tabIndex).toBe(0);
    } finally {
      watch.restore();
      restore();
    }
  });

  it("is disabled with the strip", async () => {
    const restore = layOut(240, WIDTHS);
    render(<Places disabled />);
    restore();
    await settle();
    expect((screen.getByRole("combobox", { name: "Ablageort" }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("leaves the arrow keys to the dropdown in a tab strip", async () => {
    const spy = vi.fn();
    const restore = layOut(240, WIDTHS);
    render(<Places onChangeSpy={spy} activation="auto" />);
    restore();
    await settle();
    const trigger = screen.getByRole("combobox", { name: "Ablageort" });
    trigger.focus();
    // The closed dropdown steps to the next option on its own; the hidden
    // tabs take no part.
    await settle(() => fireEvent.keyDown(trigger, { key: "ArrowRight" }));
    expect(spy.mock.calls).toEqual([["share"]]);
    expect(document.activeElement).toBe(trigger);
  });

  it("keeps the panel of a tab strip named by its chosen tab", async () => {
    const restore = layOut(240, WIDTHS);
    render(
      <>
        <Places activation="auto" panelId="place-panel" />
        <div role="tabpanel" id="place-panel" aria-labelledby={selectorTabId("place-panel", "rest")} />
      </>,
    );
    restore();
    await settle();
    expect(screen.getByRole("combobox", { name: "Ablageort" })).toBeTruthy();
    expect(screen.getByRole("tabpanel", { name: "Empfangsserver von Schwiegereltern Tower Gmunden Keller" })).toBeTruthy();
  });
});

describe("Selector width", () => {
  it("spans its box at both scales and in both stylings", () => {
    for (const props of [{}, { equalWidth: true }, { variant: "chip" as const }]) {
      cleanup();
      render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} {...props} />);
      const list = screen.getByRole("tablist");
      expect(classes(list)).toContain("w-full");
      expect(list.style.width).toBe("");
    }
  });

  it("hugs its segments with `inline`, for a toolbar row", () => {
    const restore = layOut(900, oneLine(90, 106, 64));
    try {
      render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} inline />);
      const list = screen.getByRole("tablist");
      expect(classes(list)).toContain("max-w-full");
      expect(parseFloat(list.style.width)).toBeLessThan(900);
    } finally {
      restore();
    }
  });

  it("shows the labels of a strip in a box sized by its content, which gives the track no room", () => {
    const restore = layOut(0, oneLine(90, 106, 64));
    try {
      render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} inline />);
      const list = screen.getByRole("tablist");
      expect(parseFloat(list.style.width)).toBeGreaterThan(0);
      expect(list.hasAttribute("data-listed")).toBe(false);
    } finally {
      restore();
    }
  });

  it("keeps to one row whose labels do not size it, and never needs self-start", () => {
    render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} equalWidth />);
    const list = classes(screen.getByRole("tablist"));
    expect(list).toContain("flex-nowrap");
    expect(list).not.toContain("flex-wrap");
    // Without it a grid or flex parent grows to hold the whole row, and the
    // strip never sees that it has run out of room.
    expect(list).toContain("[contain:inline-size]");
    expect(list).not.toContain("self-start");
  });

  it("lets an unpinned segment grow from its label into the row", () => {
    render(<OneOfThree />);
    expect(screen.getByRole("tab", { name: "Alpha" }).style.flex).toBe("1 0 auto");
  });
});

describe("Selector equalWidth", () => {
  it("pins every segment to the widest label and grows it into its share of the row", () => {
    const restore = layOut(900, oneLine(220, 180, 260));
    try {
      render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} equalWidth />);
      for (const id of ["a", "b", "c"]) {
        expect(seg(id).style.minWidth).toBe("260px");
        expect(seg(id).style.flex).toBe("1 1 0px");
      }
    } finally {
      restore();
    }
  });

  it("never pins narrower than MIN_PINNED_WIDTH while the row has room for it", () => {
    const restore = layOut(900, oneLine(60, 40, 80));
    try {
      render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} equalWidth />);
      for (const id of ["a", "b", "c"]) expect(seg(id).style.minWidth).toBe(`${MIN_PINNED_WIDTH}px`);
    } finally {
      restore();
    }
  });

  it("lets the floor give way to an even share of a narrow row, keeping the options side by side", () => {
    const restore = layOut(320, oneLine(90, 97, 80));
    try {
      render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} equalWidth />);
      expect(seg("a").style.minWidth).toBe(`${Math.floor((320 - 2 * 3.2) / 3)}px`);
    } finally {
      restore();
    }
  });

  it("shares the row by the labels once the pinned widths do not fit it", () => {
    const six = ["a", "b", "c", "d", "e", "f"].map((id) => ({ id, label: id.toUpperCase() }));
    const restore = layOut(700, { a: 150, b: 60, c: 60, d: 60, e: 60, f: 60 });
    try {
      render(<Selector items={six} label="Test strip" active="a" onChange={() => {}} equalWidth />);
      for (const item of six) {
        expect(seg(item.id).style.flex).toBe("1 0 auto");
        expect(seg(item.id).style.minWidth).toBe("");
      }
    } finally {
      restore();
    }
  });

  it("caps the pinned width, so one long label sizes its own segment instead of widening every one", () => {
    const restore = layOut(1400, oneLine(500, 90, 90));
    try {
      render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} equalWidth />);
      for (const id of ["a", "b", "c"]) {
        expect(seg(id).style.flex).toBe("1 0 auto");
        expect(seg(id).style.minWidth).toBe("");
      }
    } finally {
      restore();
    }
  });

  it("keeps every label on one line, pinned or not", () => {
    render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} equalWidth />);
    expect(labelOf("a").className).toContain("truncate");
    cleanup();
    render(<OneOfThree />);
    expect(labelOf("a").className).toContain("truncate");
  });

  it("puts the row's flex on the span that wraps a disabled segment with a tip", () => {
    const restore = layOut(900, oneLine(220, 180, 260));
    try {
      render(
        <Selector
          items={[ITEMS[0], { ...ITEMS[1], disabled: true, title: "Pick a folder first" }, ITEMS[2]]}
          label="Test strip"
          active="a"
          onChange={() => {}}
          equalWidth
        />
      );
      const wrapper = seg("b").parentElement!;
      expect(wrapper.tagName).toBe("SPAN");
      expect(wrapper.style.minWidth).toBe("260px");
    } finally {
      restore();
    }
  });

  it("ends a hugging strip where its pinned segments do", () => {
    const restore = layOut(900, oneLine(60, 40, 80));
    try {
      render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} equalWidth inline variant="chip" />);
      for (const id of ["a", "b", "c"]) expect(seg(id).style.flex).toBe(`1 0 ${MIN_PINNED_WIDTH}px`);
      expect(parseFloat(screen.getByRole("tablist").style.width)).toBeCloseTo(3 * MIN_PINNED_WIDTH + 2 * 3.2 + 1);
    } finally {
      restore();
    }
  });

  it("gives a hugging strip that runs out of room its whole box", () => {
    const eight = ["a", "b", "c", "d", "e", "f", "g", "h"].map((id) => ({ id, label: id.toUpperCase() }));
    const restore = layOut(900, Object.fromEntries(eight.map((i) => [i.id, 150])));
    try {
      render(
        <Selector items={eight} label="Test strip" select="many" active={new Set(["a"])} onChange={() => {}} equalWidth inline variant="chip" />,
      );
      expect(screen.getByRole("group").style.width).toBe("100%");
      for (const item of eight) expect(seg(item.id).style.flex).toBe("1 1 0px");
    } finally {
      restore();
    }
  });

  it("keeps its pinned width while the strip is disabled and after", () => {
    const restore = layOut(900, oneLine(220, 180, 260));
    const watch = watchResizes();
    const items = ITEMS.map((item) => ({ ...item, tip: `${item.label} tip` }));
    try {
      const strip = (disabled: boolean) => (
        <Selector items={items} label="Test strip" active="a" onChange={() => {}} equalWidth disabled={disabled} />
      );
      const { rerender } = render(strip(false));
      rerender(strip(true));
      watch.resize();
      expect(seg("a").parentElement!.style.minWidth).toBe("260px");
      rerender(strip(false));
      watch.resize();
      for (const id of ["a", "b", "c"]) expect(seg(id).style.minWidth).toBe("260px");
    } finally {
      watch.restore();
      restore();
    }
  });

  it("gives a \"well\" strip the fixed --badge-md height", () => {
    render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} equalWidth />);
    const tab = screen.getByRole("tab", { name: "Alpha" });
    expect(tab.className).toContain("h-[var(--badge-md)]");
    expect(tab.className).toContain("justify-center");
  });

  it("keyboard navigation still works with equalWidth", () => {
    const spy = vi.fn();
    function EqualWidthThree() {
      const [active, setActive] = useState("a");
      return (
        <Selector
          items={ITEMS}
          label="Test strip"
          select="one"
          active={active}
          onChange={(id) => {
            setActive(id);
            spy(id);
          }}
          equalWidth
        />
      );
    }
    render(<EqualWidthThree />);
    screen.getByRole("tab", { name: "Alpha" }).focus();
    fireEvent.keyDown(screen.getByRole("tablist"), { key: "ArrowRight" });
    expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Beta" }));
    expect(spy).toHaveBeenCalledWith("b");
  });
});

describe("Selector fit", () => {
  const ICON_TWO: SelectorItem[] = [
    { id: "a", label: "Alpha", icon: <span /> },
    { id: "b", label: "Beta", icon: <span /> },
  ];

  it("shares the row evenly up to MAX_PINNED_WIDTH", () => {
    render(<Selector items={ICON_TWO} label="Test strip" active="a" onChange={() => {}} fit />);
    const list = screen.getByRole("tablist");
    expect(classes(list)).toContain("flex-nowrap");
    expect(classes(list)).toContain("w-full");
    const tab = screen.getByRole("tab", { name: "Alpha" });
    expect(tab.style.flex).toBe("1 1 0px");
    expect(tab.style.maxWidth).toBe(`${MAX_PINNED_WIDTH}px`);
  });

  it("drops every segment to its glyph once the labels together no longer fit the row", () => {
    const restore = layOut(200, oneLine(500, 90));
    try {
      render(<Selector items={ICON_TWO} label="Test strip" active="a" onChange={() => {}} fit />);
      expect(labelOf("a").className).toContain("sr-only");
      expect(seg("a").style.flex).toBe("1 1 0px");
      expect(bubbleOn("a")).toBe("Alpha");
    } finally {
      restore();
    }
  });

  it("keeps the labels on screen while they fit the row together, even when one is wider than an even share", () => {
    const restore = layOut(400, oneLine(250, 90));
    try {
      render(<Selector items={ICON_TWO} label="Test strip" active="a" onChange={() => {}} fit />);
      expect(labelOf("a").className).not.toContain("sr-only");
      expect(seg("a").style.flex).toBe("1 0 auto");
    } finally {
      restore();
    }
  });

  it("shares the row evenly while the widest label fits an even share", () => {
    const restore = layOut(400, oneLine(150, 90));
    try {
      render(<Selector items={ICON_TWO} label="Test strip" active="a" onChange={() => {}} fit />);
      expect(labelOf("a").className).not.toContain("sr-only");
      expect(seg("a").style.flex).toBe("1 1 0px");
    } finally {
      restore();
    }
  });

  it("turns into the dropdown instead where an item has no glyph to fall back to", () => {
    const restore = layOut(120, oneLine(500, 90));
    try {
      render(<Selector items={ITEMS.slice(0, 2)} label="Test strip" active="a" onChange={() => {}} fit />);
      expect(labelOf("a").className).not.toContain("sr-only");
      expect(document.querySelector("[data-sel-list] [role='combobox']")).not.toBeNull();
    } finally {
      restore();
    }
  });
});

// The well is the default styling, at two scales: with and without
// equalWidth. These tests keep the two scales from drifting apart.
describe("Selector well at both scales", () => {
  it("the chip styling renders none of the groove's classes", () => {
    render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} variant="chip" />);
    expect(screen.getByRole("tablist").className).not.toContain("bg-stone-surface3");
    const tab = screen.getByRole("tab", { name: "Alpha" });
    expect(tab.className).not.toContain("--badge-md");
    expect(screen.getByRole("tab", { name: "Beta" }).className).toContain("bg-stone-surface2");
  });

  // The groove sits on a Card (surface) or a CadenceBuilder well (surface2),
  // and surface3 is the only token distinct from both.
  it("the strip is a groove at surface3, not surface2, which would vanish inside a surface2 well", () => {
    for (const props of [{}, { equalWidth: true }]) {
      cleanup();
      render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} {...props} />);
      const list = screen.getByRole("tablist");
      expect(list.className).toContain("bg-stone-surface3");
      expect(list.className).not.toContain("bg-stone-surface2");
      expect(list.className).toContain("rounded-pill");
      // The standard groove ring; a thinner one does not read as an enclosure.
      expect(list.className).toContain("gap-[0.2rem]");
      expect(list.className).toContain("p-[0.2rem]");
    }
  });

  // An unselected option is not a badge, so idle segments have no fill.
  it("idle segments are transparent at both scales while the active segment fills with the accent", () => {
    for (const props of [{}, { equalWidth: true }]) {
      cleanup();
      render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} {...props} />);
      const active = screen.getByRole("tab", { name: "Alpha" });
      const idle = screen.getByRole("tab", { name: "Beta" });
      expect(active.className).toContain("bg-accent");
      expect(active.className).toContain("text-accentContrast");
      expect(idle.className).toContain("bg-transparent");
      expect(idle.className).not.toContain("bg-stone-surface ");
      expect(idle.className).not.toContain("bg-stone-surface2");
      expect(idle.className).not.toContain("bg-stone-surface3");
      // In round the groove is a pill with a pill inside it.
      expect(active.className).toContain("rounded-pill");
      expect(idle.className).toContain("rounded-pill");
      // A background crossfade, with no sliding thumb element.
      expect(active.className).toContain("[transition:background-color_120ms_ease]");
      expect(screen.getByRole("tablist").querySelectorAll("[data-sel-id]").length).toBe(ITEMS.length);
    }
  });

  it("the two scales differ only in pinning", () => {
    render(<Selector items={ITEMS} label="Small" active="a" onChange={() => {}} />);
    const smallList = screen.getByRole("tablist").className;
    const smallTab = (screen.getByRole("tab", { name: "Alpha" }) as HTMLElement).className;
    cleanup();
    render(<Selector items={ITEMS} label="Big" active="a" onChange={() => {}} equalWidth />);
    const bigList = screen.getByRole("tablist").className;
    const bigTab = (screen.getByRole("tab", { name: "Alpha" }) as HTMLElement).className;

    expect(bigList).toBe(smallList);

    // The segment differs by one sanctioned rider, the pinning classes the big
    // scale carries. They are stripped before the byte-identity compare, so the
    // guard keeps catching any second divergence. Both scales take the touch
    // height, since the big scale's fixed height stays under it.
    const PIN = ["text-center", "h-[var(--badge-md)]"];
    const TOUCH = "pointer-coarse:min-h-(--btn-h-key)";
    const strip = (s: string) =>
      s
        .split(/\s+/)
        .filter((c) => !PIN.includes(c))
        .join(" ");
    expect(strip(bigTab)).toBe(strip(smallTab));
    for (const c of PIN) {
      expect(bigTab.split(/\s+/)).toContain(c);
      expect(smallTab.split(/\s+/)).not.toContain(c);
    }
    expect(smallTab.split(/\s+/)).toContain(TOUCH);
    expect(bigTab.split(/\s+/)).toContain(TOUCH);
  });

  it("without equalWidth a strip has no pinned width or fixed height", () => {
    render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} />);
    const tab = screen.getByRole("tab", { name: "Alpha" });
    expect(tab.className).not.toContain("h-[var(--badge-md)]");
    expect(tab.style.minWidth).toBe("");
  });

  it("arrow keys still move focus and select at both scales", () => {
    for (const props of [{}, { equalWidth: true }]) {
      cleanup();
      const spy = vi.fn();
      function WellThree() {
        const [active, setActive] = useState("a");
        return (
          <Selector
            items={ITEMS}
            label="Test strip"
            select="one"
            active={active}
            onChange={(id) => {
              setActive(id);
              spy(id);
            }}
            {...props}
          />
        );
      }
      render(<WellThree />);
      screen.getByRole("tab", { name: "Alpha" }).focus();
      fireEvent.keyDown(screen.getByRole("tablist"), { key: "ArrowRight" });
      expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Beta" }));
      expect(spy).toHaveBeenCalledWith("b");
      expect((screen.getByRole("tab", { name: "Beta" }) as HTMLElement).tabIndex).toBe(0);
      expect((screen.getByRole("tab", { name: "Alpha" }) as HTMLElement).tabIndex).toBe(-1);
    }
  });

  it("ArrowRight still moves backward under RTL in the well", () => {
    render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} />);
    const list = screen.getByRole("tablist");
    list.style.direction = "rtl";
    screen.getByRole("tab", { name: "Beta" }).focus();
    fireEvent.keyDown(list, { key: "ArrowRight" });
    expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Alpha" }));
  });

  it("every segment reads the strip's one colour at both scales", async () => {
    for (const props of [{}, { equalWidth: true }]) {
      cleanup();
      render(<Selector items={ITEMS} label="Test strip" active="a" onChange={() => {}} {...props} />);
      await act(async () => {});
      const strip = screen.getByRole("tablist");
      const tabs = Array.from(strip.querySelectorAll<HTMLElement>("[data-sel-id]"));
      expect(tabs.length).toBe(ITEMS.length);
      // hueVars() lands the colour on the strip, and each segment's .glim-hue
      // turns it into the accent its chosen fill resolves.
      expect(strip.style.getPropertyValue("--item-hue")).not.toBe("");
      tabs.forEach((tab) => expect(tab.className).toContain("glim-hue"));
      expect(tabs[0].className).toContain("glim-active");
    }
  });
});

describe("Selector iconOnly and tip", () => {
  const ICON_ITEMS: SelectorItem[] = [
    { id: "local", label: "Local", icon: <span data-testid="icon-local" />, iconOnly: true, tip: "Local path on this host" },
    { id: "remote", label: "Remote", icon: <span data-testid="icon-remote" />, iconOnly: true, tip: "Remote restic repository" },
  ];

  it("iconOnly hides the visible label text but keeps it as the accessible name via aria-label", () => {
    render(<Selector items={ICON_ITEMS} label="Path mode" active="local" onChange={() => {}} />);
    // Finding it by name checks that aria-label supplies the accessible name.
    const local = screen.getByRole("tab", { name: "Local" });
    expect(local.querySelector("span.truncate")).toBeNull();
    expect(local.getAttribute("aria-label")).toBe("Local");
    expect(local.querySelector("[data-testid='icon-local']")).not.toBeNull();
  });

  it("a non-iconOnly item keeps its visible label and gets no aria-label", () => {
    render(<OneOfThree />);
    const alpha = screen.getByRole("tab", { name: "Alpha" });
    expect(alpha.querySelector("span.truncate")).not.toBeNull();
    expect(alpha.getAttribute("aria-label")).toBeNull();
  });

  it("hovering an item with `tip` reveals a portal-rendered .glim-bubble tooltip with that text", () => {
    render(<Selector items={ICON_ITEMS} label="Path mode" active="local" onChange={() => {}} />);
    expect(document.querySelector(".glim-bubble")).toBeNull();
    fireEvent.mouseEnter(screen.getByRole("tab", { name: "Local" }));
    const bubble = document.querySelector(".glim-bubble");
    expect(bubble).not.toBeNull();
    expect(bubble?.textContent).toBe("Local path on this host");
  });

  it("moving the mouse off the item hides the tooltip again", () => {
    render(<Selector items={ICON_ITEMS} label="Path mode" active="local" onChange={() => {}} />);
    const tab = screen.getByRole("tab", { name: "Local" });
    fireEvent.mouseEnter(tab);
    expect(document.querySelector(".glim-bubble")).not.toBeNull();
    fireEvent.mouseLeave(tab);
    expect(document.querySelector(".glim-bubble")).toBeNull();
  });

  it("focusing an item with `tip` also reveals the tooltip", () => {
    render(<Selector items={ICON_ITEMS} label="Path mode" active="local" onChange={() => {}} />);
    const remote = screen.getByRole("tab", { name: "Remote" });
    fireEvent.keyDown(document.body, { key: "Tab" });
    act(() => remote.focus());
    const bubble = document.querySelector(".glim-bubble");
    expect(bubble?.textContent).toBe("Remote restic repository");
    act(() => remote.blur());
    expect(document.querySelector(".glim-bubble")).toBeNull();
  });

  it("an item with no `tip` never renders a tooltip on hover, and stays a plain click/keyboard target", () => {
    const spy = vi.fn();
    render(<OneOfThree onChangeSpy={spy} />);
    const alpha = screen.getByRole("tab", { name: "Alpha" });
    fireEvent.mouseEnter(alpha);
    expect(document.querySelector(".glim-bubble")).toBeNull();
    fireEvent.click(screen.getByRole("tab", { name: "Beta" }));
    expect(spy).toHaveBeenCalledWith("b");
  });

  it("arrow keys still move the roving tabindex and select with iconOnly and tip items", () => {
    const spy = vi.fn();
    function IconTwo() {
      const [active, setActive] = useState("local");
      return (
        <Selector
          items={ICON_ITEMS}
          label="Path mode"
          select="one"
          active={active}
          onChange={(id) => {
            setActive(id);
            spy(id);
          }}
        />
      );
    }
    render(<IconTwo />);
    screen.getByRole("tab", { name: "Local" }).focus();
    fireEvent.keyDown(screen.getByRole("tablist"), { key: "ArrowRight" });
    expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Remote" }));
    expect(spy).toHaveBeenCalledWith("remote");
    expect((screen.getByRole("tab", { name: "Remote" }) as HTMLElement).tabIndex).toBe(0);
    expect((screen.getByRole("tab", { name: "Local" }) as HTMLElement).tabIndex).toBe(-1);
  });
});

// When the label engine hides a segment's text, the segment names itself in
// the .glim-bubble tooltip, and title is never a native attribute.
describe("Selector glyph mode names its segments", () => {
  const PLAIN: SelectorItem[] = [
    { id: "a", label: "Alpha", icon: <span data-testid="icon-a" /> },
    { id: "b", label: "Beta", icon: <span data-testid="icon-b" /> },
  ];
  const WITH_TIPS: SelectorItem[] = [
    { id: "local", label: "Local", icon: <span />, tip: "Local path on this host" },
    { id: "remote", label: "Remote", icon: <span />, tip: "Remote restic repository" },
  ];

  afterEach(() => {
    // Both axes are persisted and would leak into later files.
    setLabelMode("tabs", "textGlyph");
    setLabelMode("buttons", "textGlyph");
    localStorage.clear();
  });

  it("falls back to the label when a hidden segment carries no tip of its own", () => {
    setLabelMode("buttons", "glyph");
    render(<Selector items={PLAIN} label="Test strip" active="a" onChange={() => {}} />);
    const alpha = screen.getByRole("tab", { name: "Alpha" });
    expect(alpha.querySelector("span.truncate")).toBeNull();
    fireEvent.mouseEnter(alpha);
    expect(document.querySelector(".glim-bubble")?.textContent).toBe("Alpha");
  });

  it("lets an explicit tip win outright rather than joining it to the label", () => {
    setLabelMode("buttons", "glyph");
    render(<Selector items={WITH_TIPS} label="Path mode" active="local" onChange={() => {}} />);
    fireEvent.mouseEnter(screen.getByRole("tab", { name: "Local" }));
    // These tips are full sentences that replace the label, not add to it.
    expect(document.querySelector(".glim-bubble")?.textContent).toBe("Local path on this host");
  });

  it("says nothing on hover while a segment still shows its own words", () => {
    render(<Selector items={PLAIN} label="Test strip" active="a" onChange={() => {}} />);
    fireEvent.mouseEnter(screen.getByRole("tab", { name: "Alpha" }));
    expect(document.querySelector(".glim-bubble")).toBeNull();
  });

  it("moves `title` out of the native attribute and into the bubble, reachable while disabled", () => {
    const items: SelectorItem[] = [
      { id: "a", label: "Alpha", disabled: true, title: "Pick a target folder first" },
      { id: "b", label: "Beta" },
    ];
    const { container } = render(
      <Selector items={items} label="Test strip" active="b" onChange={() => {}} />
    );
    const alpha = screen.getByRole("tab", { name: "Alpha" });
    expect(alpha.getAttribute("title")).toBeNull();
    // A disabled button emits no mouse events, so the hover lands on the
    // tooltip's wrapper instead.
    const wrapper = container.querySelector("span.inline-flex") as HTMLElement;
    expect(wrapper.contains(alpha)).toBe(true);
    fireEvent.mouseEnter(wrapper);
    expect(document.querySelector(".glim-bubble")?.textContent).toBe("Pick a target folder first");
  });

  it("gives a disabled item with a title an accessible description, with no hover needed", () => {
    const items: SelectorItem[] = [
      { id: "a", label: "Alpha", disabled: true, title: "Pick a target folder first" },
      { id: "b", label: "Beta" },
    ];
    render(<Selector items={items} label="Test strip" active="b" onChange={() => {}} />);
    const alpha = screen.getByRole("tab", { name: "Alpha" });
    const describedBy = alpha.getAttribute("aria-describedby");
    expect(describedBy).toBeTruthy();
    const desc = document.getElementById(describedBy!);
    expect(desc?.textContent).toBe("Pick a target folder first");
    expect(desc?.className).toContain("sr-only");
    // No hover or focus happened, so the bubble itself stays closed.
    expect(document.querySelector(".glim-bubble")).toBeNull();
  });

  // A strip follows the axis its size implies: lg is a page-level tab strip
  // and follows "tabs", any other size sits in a form row and follows
  // "buttons". Both directions are checked, since one alone would pass on a
  // component that reads the wrong axis everywhere.
  it("reads the buttons axis for a form-row strip, and only that one", () => {
    setLabelMode("tabs", "glyph");
    render(<Selector items={PLAIN} label="Test strip" active="a" onChange={() => {}} />);
    // Tabs is hiding labels and this strip does not care: its words stay.
    expect(screen.getByRole("tab", { name: "Alpha" }).querySelector("span.truncate")).not.toBeNull();
  });

  it("reads the tabs axis for a page-level strip, and only that one", () => {
    setLabelMode("buttons", "glyph");
    render(
      <Selector items={PLAIN} label="Test strip" size="lg" active="a" onChange={() => {}} />
    );
    // Buttons is hiding labels and the tab strip does not care.
    expect(screen.getByRole("tab", { name: "Alpha" }).querySelector("span.truncate")).not.toBeNull();
  });

  it("joins `title` to the name once the label is hidden, keeping both", () => {
    setLabelMode("buttons", "glyph");
    render(
      <Selector
        items={[{ id: "a", label: "Alpha", icon: <span />, title: "Busy right now" }]}
        label="Test strip"
        active="a"
        onChange={() => {}}
      />
    );
    fireEvent.mouseEnter(screen.getByRole("tab", { name: "Alpha" }));
    expect(document.querySelector(".glim-bubble")?.textContent).toBe("Alpha: Busy right now");
  });

  // The Settings tab strip passes title: label so a truncated label can still
  // be read in full; joining it to the name would repeat it.
  it("collapses a `title` that only repeats the name", () => {
    for (const mode of ["glyph", "textGlyph"] as const) {
      cleanup();
      setLabelMode("tabs", mode);
      render(
        <Selector
          items={[{ id: "general", label: "Allgemein", icon: <span />, title: "Allgemein" }]}
          label="Settings sections"
          active="general"
          onChange={() => {}}
        />
      );
      fireEvent.mouseEnter(screen.getByRole("tab", { name: "Allgemein" }));
      // In text mode the title stands alone.
      expect(document.querySelector(".glim-bubble")?.textContent).toBe("Allgemein");
    }
  });
});

// Under rainbow a selector that sets a value wears one colour, its place among
// the selectors of its page or window. A tab strip keeps a colour per tab.
describe("Selector colours under rainbow", () => {
  const position = (strip: HTMLElement) => strip.dataset.hue;
  const strips = () => screen.getAllByRole("tablist");

  it("counts the selectors of a page in the order they stand", async () => {
    render(
      <main id="bv-main">
        <Selector items={ITEMS} label="First" active="a" onChange={() => {}} />
        <Selector items={ITEMS} label="Second" active="b" onChange={() => {}} />
        <Selector items={ITEMS} label="Third" active="c" onChange={() => {}} />
      </main>,
    );
    await act(async () => {});
    expect(strips().map(position)).toEqual(["0", "1", "2"]);
    expect(strips()[1].style.getPropertyValue("--item-hue")).toBe("var(--rb-1)");
  });

  it("counts again when a selector before the others goes", async () => {
    function Page({ first }: { first: boolean }) {
      return (
        <main id="bv-main">
          {first && <Selector items={ITEMS} label="First" active="a" onChange={() => {}} />}
          <Selector items={ITEMS} label="Second" active="b" onChange={() => {}} />
        </main>
      );
    }
    const { rerender } = render(<Page first />);
    await act(async () => {});
    expect(screen.getByRole("tablist", { name: "Second" }).dataset.hue).toBe("1");
    rerender(<Page first={false} />);
    await act(async () => {});
    expect(screen.getByRole("tablist", { name: "Second" }).dataset.hue).toBe("0");
  });

  it("counts a window's selectors on their own, so the page keeps its colours", async () => {
    function Page({ open }: { open: boolean }) {
      return (
        <>
          <main id="bv-main">
            <Selector items={ITEMS} label="Page" active="a" onChange={() => {}} />
            <Selector items={ITEMS} label="Page two" active="a" onChange={() => {}} />
          </main>
          {open && (
            <div role="dialog" aria-modal="true">
              <Selector items={ITEMS} label="Window" active="a" onChange={() => {}} />
            </div>
          )}
        </>
      );
    }
    const { rerender } = render(<Page open={false} />);
    await act(async () => {});
    const before = strips().map(position);
    rerender(<Page open />);
    await act(async () => {});
    expect(screen.getByRole("tablist", { name: "Window" }).dataset.hue).toBe("0");
    expect([screen.getByRole("tablist", { name: "Page" }), screen.getByRole("tablist", { name: "Page two" })].map(position)).toEqual(before);
  });

  it("keeps a colour per tab in a tab strip, counted from its start", async () => {
    render(<Selector items={ITEMS} label="Tabs" active="a" onChange={() => {}} hueOffset={1} />);
    await act(async () => {});
    const tabs = ITEMS.map((it) => screen.getByRole("tab", { name: it.label }));
    expect(tabs.map((tab) => tab.style.getPropertyValue("--item-hue"))).toEqual(["var(--rb-1)", "var(--rb-2)", "var(--rb-3)"]);
    expect(tabs[1].className).toContain("glim-hue-icon");
    expect(screen.getByRole("tablist").dataset.hue).toBeUndefined();
  });

  it("is ignored when the selector is not hued at all", async () => {
    render(<Selector items={ITEMS} label="Flat" active="a" onChange={() => {}} hue={false} hueOffset={3} />);
    await act(async () => {});
    for (const it of ITEMS) expect(screen.getByRole("tab", { name: it.label }).style.getPropertyValue("--item-hue")).toBe("");
  });
});

describe("Selector with activation=\"manual\"", () => {
  function Manual({ spy }: { spy: (id: string) => void }) {
    const [active, setActive] = useState("a");
    return (
      <Selector
        items={ITEMS}
        label="Placement"
        activation="manual"
        active={active}
        onChange={(id) => {
          setActive(id);
          spy(id);
        }}
      />
    );
  }

  it("announces a radio group with the chosen segment checked rather than a tablist", () => {
    render(<Manual spy={vi.fn()} />);
    expect(screen.queryByRole("tablist")).toBeNull();
    expect(screen.getByRole("radiogroup", { name: "Placement" })).toBeTruthy();
    const alpha = screen.getByRole("radio", { name: "Alpha" });
    expect(alpha.getAttribute("aria-checked")).toBe("true");
    expect(alpha.hasAttribute("aria-pressed")).toBe(false);
    expect(screen.getByRole("radio", { name: "Beta" }).getAttribute("aria-checked")).toBe("false");
  });

  it("moves focus with the arrow keys, Home and End without choosing", () => {
    const spy = vi.fn();
    render(<Manual spy={spy} />);
    screen.getByRole("radio", { name: "Alpha" }).focus();
    const bar = screen.getByRole("radiogroup");
    fireEvent.keyDown(bar, { key: "ArrowRight" });
    expect(document.activeElement).toBe(screen.getByRole("radio", { name: "Beta" }));
    fireEvent.keyDown(bar, { key: "End" });
    fireEvent.keyDown(bar, { key: "Home" });
    fireEvent.keyDown(bar, { key: "ArrowLeft" });
    expect(document.activeElement).toBe(screen.getByRole("radio", { name: "Gamma" }));
    expect(spy).not.toHaveBeenCalled();
  });

  it("chooses once for Enter and the click the browser sends with it", () => {
    const spy = vi.fn();
    render(<Manual spy={spy} />);
    const beta = screen.getByRole("radio", { name: "Beta" });
    beta.focus();
    fireEvent.keyDown(screen.getByRole("radiogroup"), { key: "Enter" });
    fireEvent.click(beta);
    expect(spy).toHaveBeenCalledTimes(1);
    expect(spy).toHaveBeenCalledWith("b");
  });
});
