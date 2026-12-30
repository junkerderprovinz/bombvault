// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { setLabelMode } from "../lib/controls";
import { I18nProvider } from "../lib/i18n";
import { ConfirmButton } from "./ConfirmButton";

function renderButton(props: Partial<Parameters<typeof ConfirmButton>[0]> = {}) {
  const onConfirm = vi.fn();
  render(
    <I18nProvider>
      <ConfirmButton label="Delete" labelKey="common.delete" onConfirm={onConfirm} glyph={<svg data-testid="g" />} {...props} />
      <button type="button">elsewhere</button>
    </I18nProvider>
  );
  return onConfirm;
}

beforeEach(() => {
  localStorage.clear();
  setLabelMode("buttons", "text");
});

afterEach(() => {
  vi.useRealTimers();
  cleanup();
  localStorage.clear();
});

it("turns into the question on the first click and does nothing yet", () => {
  const onConfirm = renderButton();
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  expect(screen.getByRole("button", { name: "Really delete?" })).toBeTruthy();
  expect(onConfirm).not.toHaveBeenCalled();
});

it("performs the action on the second click and rests again", () => {
  const onConfirm = renderButton();
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  fireEvent.click(screen.getByRole("button", { name: "Really delete?" }));
  expect(onConfirm).toHaveBeenCalledTimes(1);
  expect(screen.getByRole("button", { name: "Delete" })).toBeTruthy();
});

it("rests without colour unless its place asks for the accent", () => {
  renderButton();
  expect(screen.getByRole("button", { name: "Delete" }).className).toContain("glim-btn-neutral");
  cleanup();
  renderButton({ tone: "accent" });
  expect(screen.getByRole("button", { name: "Delete" }).className).not.toContain("glim-btn-neutral");
});

it("rests in the tone of the buttons around it and asks in the danger fill", () => {
  renderButton({ tone: "neutral" });
  expect(screen.getByRole("button", { name: "Delete" }).className).toContain("glim-btn-neutral");
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  const asking = screen.getByRole("button", { name: "Really delete?" });
  expect(asking.className).not.toContain("glim-btn-neutral");
  expect(asking.className).toContain("glim-confirm-button--armed");
});

it("shows its glyph alone where there is no room, and the question in words", () => {
  renderButton({ glyphOnly: true });
  const rest = screen.getByRole("button", { name: "Delete" });
  expect(rest.querySelector(".sr-only")?.textContent).toBe("Delete");
  fireEvent.click(rest);
  expect(screen.getByRole("button", { name: "Really delete?" }).querySelector(".glim-btn-label")?.textContent).toBe("Really delete?");
});

it("asks the question of its verb", () => {
  renderButton({ verb: "remove" });
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  expect(screen.getByRole("button", { name: "Really remove?" })).toBeTruthy();
});

it("asks a question of the caller's own", () => {
  renderButton({ question: "Really delete, last copies included?" });
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  expect(screen.getByRole("button", { name: "Really delete, last copies included?" })).toBeTruthy();
});

it("rests again after four seconds", () => {
  vi.useFakeTimers();
  const onConfirm = renderButton();
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  act(() => {
    vi.advanceTimersByTime(4000);
  });
  expect(screen.getByRole("button", { name: "Delete" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  expect(onConfirm).not.toHaveBeenCalled();
});

it("rests again on Escape and keeps the key from reaching a window around it", () => {
  const outer = vi.fn();
  document.addEventListener("keydown", outer);
  const onConfirm = renderButton();
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  fireEvent.keyDown(screen.getByRole("button", { name: "Really delete?" }), { key: "Escape" });
  document.removeEventListener("keydown", outer);
  expect(screen.getByRole("button", { name: "Delete" })).toBeTruthy();
  expect(outer).not.toHaveBeenCalled();
  expect(onConfirm).not.toHaveBeenCalled();
});

it("rests again when a click lands elsewhere", () => {
  renderButton();
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  fireEvent.pointerDown(screen.getByRole("button", { name: "elsewhere" }));
  expect(screen.getByRole("button", { name: "Delete" })).toBeTruthy();
});

it("rests again when focus leaves it", () => {
  renderButton();
  const button = screen.getByRole("button", { name: "Delete" });
  button.focus();
  fireEvent.click(button);
  fireEvent.blur(screen.getByRole("button", { name: "Really delete?" }), { relatedTarget: screen.getByRole("button", { name: "elsewhere" }) });
  expect(screen.getByRole("button", { name: "Delete" })).toBeTruthy();
});

it("announces the question to a screen reader while armed", () => {
  renderButton();
  expect(screen.getByRole("status").textContent).toBe("");
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  expect(screen.getByRole("status").textContent).toBe("Really delete? Press again to confirm.");
});

it("rests when it becomes disabled while armed", () => {
  const onConfirm = vi.fn();
  const view = render(
    <I18nProvider>
      <ConfirmButton label="Delete" labelKey="common.delete" onConfirm={onConfirm} />
    </I18nProvider>
  );
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  view.rerender(
    <I18nProvider>
      <ConfirmButton label="Delete" labelKey="common.delete" onConfirm={onConfirm} disabled />
    </I18nProvider>
  );
  expect(screen.getByRole("button", { name: "Delete" }).hasAttribute("disabled")).toBe(true);
});

it("grows from its glyph to the question where buttons show glyphs alone", () => {
  setLabelMode("buttons", "glyph");
  renderButton();
  const button = screen.getByRole("button", { name: "Delete" });
  expect(button.querySelector(".glim-btn-label")).toBeNull();
  fireEvent.click(button);
  expect(screen.getByRole("button", { name: "Really delete?" }).querySelector(".glim-btn-label")?.textContent).toBe("Really delete?");
});

it("rests at the width of its own word and grows only when it asks", () => {
  renderButton();
  const stageOf = (el: HTMLElement) => el.className.match(/glim-btn-(xs|sm|md|lg)\b/)?.[1];
  const rest = screen.getByRole("button", { name: "Delete" });
  expect(rest.style.width).toBe("");
  const restStage = stageOf(rest);
  fireEvent.click(rest);
  const asked = screen.getByRole("button", { name: "Really delete?" });
  expect(asked.style.width).toBe("");
  expect(stageOf(asked)).not.toBe(restStage);
});

it("leaves the width to a width class of the caller, at rest and armed", () => {
  renderButton({ className: "w-full" });
  const button = screen.getByRole("button", { name: "Delete" });
  expect(button.className).toContain("w-full");
  expect(button.style.width).toBe("");
  fireEvent.click(button);
  expect(screen.getByRole("button", { name: "Really delete?" }).style.width).toBe("");
});

it("says what is at stake under the button only while it asks", () => {
  const onConfirm = renderButton({ warning: "The backups go with it." });
  expect(screen.queryByText("The backups go with it.")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  expect(screen.getByText("The backups go with it.").className).toContain("glim-confirm-warning");
  expect(screen.getByRole("status").textContent).toBe("Really delete? The backups go with it. Press again to confirm.");
  fireEvent.click(screen.getByRole("button", { name: "Really delete?" }));
  expect(onConfirm).toHaveBeenCalledTimes(1);
  expect(screen.queryByText("The backups go with it.")).toBeNull();
});

it("keeps asking when the warning under it is pressed", () => {
  renderButton({ warning: "The backups go with it." });
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  fireEvent.pointerDown(screen.getByText("The backups go with it."));
  expect(screen.getByRole("button", { name: "Really delete?" })).toBeTruthy();
});

it("keeps the room of its resting words while a shorter question stands in", () => {
  renderButton({ question: "Sure?" });
  const button = screen.getByRole("button", { name: "Delete" });
  button.style.width = "160px";
  button.style.height = "36px";
  fireEvent.click(button);
  const asking = screen.getByRole("button", { name: "Sure?" });
  expect(asking.style.getPropertyValue("--confirm-rest-w")).toBe("160px");
  expect(asking.style.getPropertyValue("--confirm-rest-h")).toBe("36px");
});
