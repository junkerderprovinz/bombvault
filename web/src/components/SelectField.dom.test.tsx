// @vitest-environment jsdom
import { useState } from "react";
import { afterEach, expect, it } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { SelectField, type SelectOption } from "./SelectField";
import { settle } from "./selectField.testsupport";

const OPTIONS: SelectOption<string>[] = [
  { value: "all", label: "All domains" },
  { value: "containers", label: "Containers" },
  { value: "vms", label: "A considerably longer option label" },
  { value: "flash", label: "Flash", disabled: true },
  { value: "files", label: "Folders" },
];

function Harness({ start = "all" }: { start?: string }) {
  const [value, setValue] = useState(start);
  return (
    <>
      <SelectField value={value} onChange={setValue} options={OPTIONS} label="Domain" />
      <output data-testid="value">{value}</output>
    </>
  );
}

afterEach(cleanup);

function trigger(): HTMLElement {
  return screen.getByRole("combobox", { name: "Domain" });
}

// fireEvent wraps the event in act(), so the state update is flushed before
// the next assertion reads it.
function wheel(el: HTMLElement, deltaY: number) {
  fireEvent.wheel(el, { deltaY });
}

it("announces as a named listbox trigger, the way a select does", () => {
  render(<Harness />);
  expect(trigger().getAttribute("aria-haspopup")).toBe("listbox");
  expect(trigger().getAttribute("aria-expanded")).toBe("false");
});

it("carries every label so the width is the widest one, not the current one", () => {
  render(<Harness />);
  // All five labels are in the trigger and four are invisible, so the width
  // is the longest label's.
  for (const o of OPTIONS) {
    expect(trigger().textContent).toContain(o.label);
  }
  const shown = [...trigger().querySelectorAll("span")].filter(
    (s) => s.className.includes("row-start-1") && !s.className.includes("invisible"),
  );
  expect(shown).toHaveLength(1);
  expect(shown[0]?.textContent).toBe("All domains");
});

it("opens a listbox and picks an option", async () => {
  render(<Harness />);
  await settle();
  await settle(() => fireEvent.click(trigger()));
  expect(trigger().getAttribute("aria-expanded")).toBe("true");
  expect(screen.getByRole("listbox", { name: "Domain" })).toBeTruthy();
  await settle(() => fireEvent.click(screen.getByRole("option", { name: "Containers" })));
  expect(screen.getByTestId("value").textContent).toBe("containers");
  // Picking closes the list.
  expect(trigger().getAttribute("aria-expanded")).toBe("false");
});

it("marks the current option as selected and keeps a disabled one out of reach", async () => {
  render(<Harness start="vms" />);
  await settle();
  await settle(() => fireEvent.click(trigger()));
  expect(screen.getByRole("option", { name: "A considerably longer option label" }).getAttribute("aria-selected")).toBe("true");
  await settle(() => fireEvent.click(screen.getByRole("option", { name: "Flash" })));
  expect(screen.getByTestId("value").textContent).toBe("vms");
});

it("picks by typing the start of a label while closed", async () => {
  render(<Harness />);
  await settle();
  trigger().focus();
  await settle(() => fireEvent.keyDown(trigger(), { key: "c" }));
  expect(screen.getByTestId("value").textContent).toBe("containers");
});

it("opens the list on the last choosable option with End while closed, and picks nothing yet", async () => {
  render(<Harness />);
  await settle();
  trigger().focus();
  await settle(() => fireEvent.keyDown(trigger(), { key: "End" }));
  expect(trigger().getAttribute("aria-expanded")).toBe("true");
  expect(screen.getByRole("option", { name: "Folders" }).hasAttribute("data-highlighted")).toBe(true);
  expect(screen.getByTestId("value").textContent).toBe("all");
});

it("opens the list on the first option with Home while closed", async () => {
  render(<Harness start="files" />);
  await settle();
  trigger().focus();
  await settle(() => fireEvent.keyDown(trigger(), { key: "Home" }));
  expect(trigger().getAttribute("aria-expanded")).toBe("true");
  expect(screen.getByRole("option", { name: "All domains" }).hasAttribute("data-highlighted")).toBe(true);
  expect(screen.getByTestId("value").textContent).toBe("files");
});

it("gives the focus back to the trigger when Escape closes the list", async () => {
  render(<Harness />);
  await settle();
  trigger().focus();
  await settle(() => fireEvent.click(trigger()));
  await waitFor(() => expect(document.activeElement?.getAttribute("role")).toBe("listbox"));
  await settle(() => fireEvent.keyDown(document.activeElement as Element, { key: "Escape" }));
  expect(trigger().getAttribute("aria-expanded")).toBe("false");
  await waitFor(() => expect(document.activeElement).toBe(trigger()));
});

it("steps with the wheel while closed and focused, and skips a disabled option", () => {
  render(<Harness start="vms" />);
  trigger().focus();
  // flash is disabled, so one notch down from vms lands on files.
  wheel(trigger(), 120);
  expect(screen.getByTestId("value").textContent).toBe("files");
  // Clamps at the end instead of wrapping.
  wheel(trigger(), 120);
  expect(screen.getByTestId("value").textContent).toBe("files");
  // Back up, over the disabled entry again.
  wheel(trigger(), -120);
  expect(screen.getByTestId("value").textContent).toBe("vms");
});

it("leaves the wheel to the page while the trigger has no focus", () => {
  render(<Harness start="vms" />);
  wheel(trigger(), 120);
  expect(screen.getByTestId("value").textContent).toBe("vms");
});

it("does not step while disabled", () => {
  render(
    <SelectField value="all" onChange={() => { throw new Error("must not fire"); }} options={OPTIONS} label="Domain" disabled />,
  );
  wheel(screen.getByRole("combobox", { name: "Domain" }), 120);
});

it("sets an option's glyph apart, so it can rest grey and take the lit option's ink", async () => {
  const withGlyph: SelectOption<string>[] = [{ value: "a", label: "Alpha", glyph: <i data-testid="mark" /> }, ...OPTIONS];
  render(<SelectField value="a" onChange={() => {}} options={withGlyph} label="Domain" />);
  await settle();
  await settle(() => fireEvent.click(trigger()));
  const option = screen.getByRole("option", { name: "Alpha" });
  expect(option.querySelector(".glim-select-glyph > [data-testid=mark]")).not.toBeNull();
});
