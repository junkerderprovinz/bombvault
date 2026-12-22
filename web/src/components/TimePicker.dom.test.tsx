// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { TimePicker } from "./TimePicker";

afterEach(cleanup);

describe("TimePicker", () => {
  it("shows a time off every step to the minute", () => {
    render(<TimePicker value="14:37" onChange={vi.fn()} label="Time" />);
    expect(screen.getByRole("spinbutton", { name: "Hours" }).textContent).toBe("14");
    expect(screen.getByRole("spinbutton", { name: "Minutes" }).textContent).toBe("37");
  });

  it("moves the minutes one at a time", () => {
    const onChange = vi.fn();
    render(<TimePicker value="14:37" onChange={onChange} label="Time" />);
    fireEvent.keyDown(screen.getByRole("spinbutton", { name: "Minutes" }), { key: "ArrowUp" });
    expect(onChange).toHaveBeenCalledWith("14:38");
  });

  it("keeps the last whole time while a segment is empty", () => {
    const onChange = vi.fn();
    render(<TimePicker value="14:37" onChange={onChange} label="Time" />);
    fireEvent.keyDown(screen.getByRole("spinbutton", { name: "Minutes" }), { key: "Backspace" });
    expect(onChange).not.toHaveBeenCalled();
  });

  it("leaves the time alone while disabled", () => {
    const onChange = vi.fn();
    render(<TimePicker value="14:37" onChange={onChange} label="Time" disabled />);
    fireEvent.keyDown(screen.getByRole("spinbutton", { name: "Minutes" }), { key: "ArrowUp" });
    expect(onChange).not.toHaveBeenCalled();
  });
});
