// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { componentText } from "@glimstone/core";
import { AccentChoice, ToneChoice } from "./AccentChoice";
import { I18nProvider } from "../lib/i18n";

const ACCENT = componentText("en").accentChoice;
const TONE = componentText("en").toneChoice;

function accentRow(value: string, onChange = vi.fn(), system?: string) {
  render(
    <I18nProvider>
      <AccentChoice label="Accent" text={ACCENT} value={value} system={system} onChange={onChange} />
    </I18nProvider>
  );
  return onChange;
}

afterEach(cleanup);

describe("AccentChoice", () => {
  it("offers the eight presets as fixed choices and one swatch of one's own", () => {
    accentRow("#FCC419");
    const radios = screen.getAllByRole("radio");
    expect(radios.map((r) => r.getAttribute("aria-label"))).toEqual([
      "Sunflower",
      "Blue",
      "Green",
      "Red",
      "Purple",
      "Orange",
      "Teal",
      "Magenta",
    ]);
    expect(screen.getByRole("button", { name: "Own colour" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /reset/i })).toBeNull();
  });

  it("marks the preset in force and hands a picked one on", () => {
    const onChange = accentRow("#1D99F3");
    expect(screen.getByRole("radio", { name: "Blue" }).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(screen.getByRole("radio", { name: "Teal" }));
    expect(onChange).toHaveBeenCalledWith("#3DDBD9");
  });

  it("puts the device's colour first behind the wand where the device gives one", () => {
    const onChange = accentRow("system", vi.fn(), "#336699");
    const first = screen.getAllByRole("radio")[0]!;
    expect(first.getAttribute("aria-label")).toBe("System colour");
    expect(first.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(screen.getByRole("radio", { name: "Red" }));
    expect(onChange).toHaveBeenCalledWith("#FF8389");
  });

  it("shows a colour of one's own on its swatch, with no preset checked", () => {
    accentRow("#123456");
    const own = screen.getByRole("button", { name: "Own colour #123456" });
    expect(own.getAttribute("aria-pressed")).toBe("true");
    expect(screen.getAllByRole("radio").every((r) => r.getAttribute("aria-checked") === "false")).toBe(true);
  });

  it("steps through the presets with the arrow keys", () => {
    const onChange = accentRow("#FCC419");
    fireEvent.keyDown(screen.getByRole("radio", { name: "Sunflower" }), { key: "ArrowRight" });
    expect(onChange).toHaveBeenCalledWith("#1D99F3");
  });

  it("mixes a colour of one's own in the colour picker", () => {
    const onChange = accentRow("#FCC419");
    fireEvent.click(screen.getByRole("button", { name: "Own colour" }));
    fireEvent.change(screen.getByLabelText("Hex"), { target: { value: "#ABCDEF" } });
    expect(onChange).toHaveBeenLastCalledWith("#abcdef");
  });
});

describe("ToneChoice", () => {
  it("follows the accent until a tone of its own is picked", () => {
    const onChange = vi.fn();
    render(
      <I18nProvider>
        <ToneChoice label="Ground tone" text={TONE} value={undefined} onChange={onChange} />
      </I18nProvider>
    );
    const follow = screen.getByRole("radio", { name: "Like the accent" });
    expect(follow.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(screen.getByRole("radio", { name: "Blue" }));
    expect(onChange).toHaveBeenCalledWith("#1D99F3");
  });

  it("goes back to following the accent from its first disc", () => {
    const onChange = vi.fn();
    render(
      <I18nProvider>
        <ToneChoice label="Ground tone" text={TONE} value="#1D99F3" onChange={onChange} />
      </I18nProvider>
    );
    fireEvent.click(screen.getByRole("radio", { name: "Like the accent" }));
    expect(onChange).toHaveBeenCalledWith(undefined);
  });
});
