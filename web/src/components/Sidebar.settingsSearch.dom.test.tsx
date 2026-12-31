// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { setLabelMode } from "../lib/controls";
import { I18nProvider, en } from "../lib/i18n";
import { SettingsSearch } from "../pages/settings/SettingsSearch";
import { SETTINGS_PAGES } from "../pages/settings/settingsPages";
import { Sidebar } from "./Sidebar";

const name = en["settings.search.placeholder"];
const magnifier = () => screen.queryByRole("button", { name });
const field = () => screen.queryByRole("combobox", { name });

function renderAt(path: string) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <I18nProvider>
        <Sidebar settings={null} authEnabled={false} />
        {path.startsWith("/settings") && <SettingsSearch pages={SETTINGS_PAGES} />}
      </I18nProvider>
    </MemoryRouter>,
  );
}

beforeEach(() => {
  localStorage.clear();
});

afterEach(() => {
  cleanup();
  localStorage.clear();
});

it("opens the search with the cursor in it and puts it away on the second click", () => {
  renderAt("/settings/general");
  expect(magnifier()?.getAttribute("aria-expanded")).toBe("false");

  fireEvent.click(magnifier()!);
  expect(document.activeElement).toBe(field());
  expect(magnifier()?.getAttribute("aria-expanded")).toBe("true");

  fireEvent.click(magnifier()!);
  expect(field()).toBeNull();
  expect(magnifier()?.getAttribute("aria-expanded")).toBe("false");
});

it("comes back empty after it was put away with text in it", () => {
  renderAt("/settings/general");
  fireEvent.click(magnifier()!);
  fireEvent.change(field()!, { target: { value: "sched" } });
  fireEvent.click(magnifier()!);
  fireEvent.click(magnifier()!);
  expect(field()).toHaveProperty("value", "");
});

it("stands beside the link rather than inside it", () => {
  renderAt("/settings/general");
  expect(magnifier()?.closest("a")).toBeNull();
});

it("shows only on the settings pages and only on a wide rail", () => {
  renderAt("/backups");
  expect(magnifier()).toBeNull();
  cleanup();

  setLabelMode("sidebar", "glyph");
  renderAt("/settings/general");
  expect(magnifier()).toBeNull();
});
