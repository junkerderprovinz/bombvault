// @vitest-environment jsdom
// Without a stored choice the interface speaks the language of the device.
import { afterEach, describe, expect, it, vi } from "vitest";
import { applyStoredLanguage } from "./i18n";

afterEach(() => {
  vi.restoreAllMocks();
  localStorage.clear();
});

describe("the device's language", () => {
  it.each([
    ["de-AT", "de"],
    ["nb-NO", "no"],
    ["nn", "no"],
    ["xx", "en"],
  ])("opens a device set to %s in %s", (device, shown) => {
    vi.spyOn(navigator, "language", "get").mockReturnValue(device);
    applyStoredLanguage();
    expect(document.documentElement.lang).toBe(shown);
  });
});
