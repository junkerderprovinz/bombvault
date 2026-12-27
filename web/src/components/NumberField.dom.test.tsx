// @vitest-environment jsdom
// The wheel must step only while the field has focus, so both the focused and
// the unfocused case are tested. The wrapper must not stretch in a column flex
// parent, or the steppers leave the edge of the field.
import { render, screen, cleanup } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { NumberField } from "./NumberField";

afterEach(cleanup);

function wheelOn(el: HTMLElement, deltaY: number) {
  const e = new WheelEvent("wheel", { deltaY, bubbles: true, cancelable: true });
  el.dispatchEvent(e);
  return e;
}

describe("NumberField, the wheel", () => {
  it("steps the value up while the field has focus", () => {
    render(<NumberField defaultValue={5} min={0} max={10} step={1} aria-label="n" />);
    const input = screen.getByLabelText("n") as HTMLInputElement;
    input.focus();
    wheelOn(input, -100); // wheel up
    expect(input.value).toBe("6");
  });

  it("steps down on the other direction", () => {
    render(<NumberField defaultValue={5} min={0} max={10} step={1} aria-label="n" />);
    const input = screen.getByLabelText("n") as HTMLInputElement;
    input.focus();
    wheelOn(input, 100);
    expect(input.value).toBe("4");
  });

  it("does nothing without focus", () => {
    render(<NumberField defaultValue={5} min={0} max={10} step={1} aria-label="n" />);
    const input = screen.getByLabelText("n") as HTMLInputElement;
    expect(input.ownerDocument.activeElement).not.toBe(input);
    wheelOn(input, -100);
    expect(input.value).toBe("5");
  });

  it("prevents the default so the page does not scroll the field away mid-adjustment", () => {
    render(<NumberField defaultValue={5} min={0} max={10} step={1} aria-label="n" />);
    const input = screen.getByLabelText("n") as HTMLInputElement;
    input.focus();
    const e = wheelOn(input, -100);
    expect(e.defaultPrevented).toBe(true);
  });

  it("leaves the page scrolling when the field is not focused", () => {
    render(<NumberField defaultValue={5} min={0} max={10} step={1} aria-label="n" />);
    const input = screen.getByLabelText("n") as HTMLInputElement;
    const e = wheelOn(input, -100);
    expect(e.defaultPrevented).toBe(false);
  });

  it("respects the field's own bounds rather than writing past them", () => {
    render(<NumberField defaultValue={10} min={0} max={10} step={1} aria-label="n" />);
    const input = screen.getByLabelText("n") as HTMLInputElement;
    input.focus();
    wheelOn(input, -100);
    expect(input.value).toBe("10");
  });

  it("ignores a wheel event with no vertical delta", () => {
    render(<NumberField defaultValue={5} min={0} max={10} step={1} aria-label="n" />);
    const input = screen.getByLabelText("n") as HTMLInputElement;
    input.focus();
    const e = wheelOn(input, 0);
    expect(input.value).toBe("5");
    expect(e.defaultPrevented).toBe(false);
  });

  it("does not step a read-only field", () => {
    render(<NumberField defaultValue={5} min={0} max={10} step={1} readOnly aria-label="n" />);
    const input = screen.getByLabelText("n") as HTMLInputElement;
    input.focus();
    wheelOn(input, -100);
    expect(input.value).toBe("5");
  });
});

describe("NumberField, the wrapper", () => {
  it("is sized by its content, so the steppers sit at the edge of the field", () => {
    render(<NumberField defaultValue={5} aria-label="n" />);
    const input = screen.getByLabelText("n") as HTMLInputElement;
    const wrap = input.parentElement!;
    // The alignment utilities stop a grid or flex parent stretching the
    // wrapper on the cross axis.
    expect(wrap.className).toContain("w-fit");
    expect(wrap.className).toContain("self-start");
    expect(wrap.className).toContain("justify-self-start");
  });

  it("takes the width the caller gives it instead of its content's", () => {
    render(<NumberField defaultValue={5} aria-label="n" wrapperClassName="w-28" className="w-full" />);
    const wrap = (screen.getByLabelText("n") as HTMLInputElement).parentElement!;
    expect(wrap.className).toContain("w-28");
    expect(wrap.className).not.toContain("w-fit");
  });

  it("still cannot outgrow a narrow parent", () => {
    render(<NumberField defaultValue={5} aria-label="n" />);
    const wrap = (screen.getByLabelText("n") as HTMLInputElement).parentElement!;
    expect(wrap.className).toContain("max-w-full");
  });

  // React draws the wrapper itself, so nothing moves the input out of the
  // place React keeps it in, and the field can go while its row stays.
  it("comes and goes inside a row that stays", () => {
    function Row({ shown }: { shown: boolean }) {
      return <div data-testid="row">{shown && <NumberField defaultValue={5} aria-label="n" />}<span>KiB/s</span></div>;
    }
    const { rerender } = render(<Row shown />);
    rerender(<Row shown={false} />);
    expect(screen.queryByLabelText("n")).toBeNull();
    rerender(<Row shown />);
    expect(screen.getByTestId("row").textContent).toContain("KiB/s");
    expect(screen.getByLabelText("n")).toBeTruthy();
  });
});

// jsdom lays nothing out, so this pins the classes the touch layout rests on.
describe("NumberField, the steppers under a coarse pointer", () => {
  it("sit side by side at the field's full height, with the padding widened to match", () => {
    render(<NumberField defaultValue={5} aria-label="n" />);
    const input = screen.getByLabelText("n") as HTMLInputElement;
    const arrows = input.nextElementSibling!;
    expect(input.className).toContain("pointer-coarse:pe-16!");
    expect(arrows.className).toContain("pointer-coarse:flex-row");
    for (const button of arrows.querySelectorAll("button")) {
      expect(button.className).toContain("pointer-coarse:h-full");
      expect(button.className).toContain("pointer-coarse:w-8");
    }
  });
});

it("keeps its arrows in place when the page around it renders again", () => {
  const { container, rerender } = render(<NumberField defaultValue={5} aria-label="n" />);
  const arrows = [...container.querySelectorAll("svg")];
  rerender(<NumberField defaultValue={5} aria-label="n" />);
  expect([...container.querySelectorAll("svg")]).toEqual(arrows);
  expect(arrows.every((a) => a.isConnected)).toBe(true);
});
