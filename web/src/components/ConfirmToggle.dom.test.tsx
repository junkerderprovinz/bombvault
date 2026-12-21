// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { I18nProvider } from "../lib/i18n";
import { ConfirmToggle } from "./ConfirmToggle";

function Harness({ onChange, start }: { onChange: (next: boolean) => void; start: boolean }) {
  const [on, setOn] = useState(start);
  return (
    <ConfirmToggle
      checked={on}
      label="Receiver"
      question="Really switch off?"
      warning="Copies already on attic stay there."
      onChange={(next) => {
        onChange(next);
        setOn(next);
      }}
    />
  );
}

function renderSwitch(start: boolean) {
  const onChange = vi.fn();
  render(
    <I18nProvider>
      <Harness start={start} onChange={onChange} />
      <button type="button">elsewhere</button>
    </I18nProvider>
  );
  return onChange;
}

const toggle = () => screen.getByRole("switch", { name: "Receiver" });

afterEach(() => {
  vi.useRealTimers();
  cleanup();
});

it("switches on at once", () => {
  const onChange = renderSwitch(false);
  fireEvent.click(toggle());
  expect(onChange).toHaveBeenCalledWith(true);
  expect(screen.queryByText("Really switch off?")).toBeNull();
});

it("asks on the first press off, with the warning, and switches off on the second", () => {
  const onChange = renderSwitch(true);
  fireEvent.click(toggle());
  expect(onChange).not.toHaveBeenCalled();
  expect(toggle().getAttribute("aria-checked")).toBe("true");
  expect(screen.getByText("Really switch off?")).toBeTruthy();
  expect(screen.getByText("Copies already on attic stay there.")).toBeTruthy();
  expect(screen.getByRole("status").textContent).toContain("Really switch off?");
  fireEvent.click(toggle());
  expect(onChange).toHaveBeenCalledWith(false);
  expect(screen.queryByText("Really switch off?")).toBeNull();
});

it("stays on when Escape, a press elsewhere or the time takes the question back", () => {
  vi.useFakeTimers();
  const onChange = renderSwitch(true);
  fireEvent.click(toggle());
  fireEvent.keyDown(toggle(), { key: "Escape" });
  expect(screen.queryByText("Really switch off?")).toBeNull();

  fireEvent.click(toggle());
  fireEvent.pointerDown(screen.getByRole("button", { name: "elsewhere" }));
  expect(screen.queryByText("Really switch off?")).toBeNull();

  fireEvent.click(toggle());
  act(() => vi.advanceTimersByTime(10000));
  expect(screen.queryByText("Really switch off?")).toBeNull();
  expect(onChange).not.toHaveBeenCalled();
});
