// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { AccentCard } from "./settings/AccentCard";
import { I18nProvider, useT } from "../lib/i18n";

const ACCENT_KEY = "bv-accent";

function Harness() {
  const { t } = useT();
  return <AccentCard t={t} />;
}

function renderCard() {
  return render(
    <I18nProvider>
      <Harness />
    </I18nProvider>
  );
}

beforeEach(() => localStorage.clear());

afterEach(() => {
  cleanup();
  localStorage.clear();
  document.documentElement.style.removeProperty("--accent");
});

describe("the accent row", () => {
  it("starts on Sunflower and offers no reset, since Sunflower is the way back", () => {
    renderCard();
    expect(screen.getByRole("radio", { name: "Sunflower" }).getAttribute("aria-checked")).toBe("true");
    expect(screen.queryByRole("button", { name: /reset/i })).toBeNull();
  });

  it("makes a picked preset the accent at once and keeps it", () => {
    renderCard();
    fireEvent.click(screen.getByRole("radio", { name: "Blue" }));
    expect(localStorage.getItem(ACCENT_KEY)).toBe("#1D99F3");
    expect(document.documentElement.style.getPropertyValue("--accent")).toBe("#1D99F3");
    expect(screen.getByRole("radio", { name: "Blue" }).getAttribute("aria-checked")).toBe("true");
  });

  it("keeps a colour of one's own beside the presets, which stay as they are", () => {
    renderCard();
    fireEvent.click(screen.getByRole("button", { name: "Own colour" }));
    fireEvent.change(screen.getByLabelText("Hex"), { target: { value: "#ABCDEF" } });
    expect(localStorage.getItem(ACCENT_KEY)).toBe("#abcdef");
    expect(screen.getByRole("button", { name: "Own colour #abcdef" }).getAttribute("aria-pressed")).toBe("true");
    expect(screen.getByRole("radio", { name: "Red" })).toBeTruthy();
  });
});
