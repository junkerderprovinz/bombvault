// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import { I18nProvider, loadLocale, useT } from "./i18n";

function Harness() {
  const { lang, setLanguage, t } = useT();
  return (
    <>
      <p data-testid="lang">{lang}</p>
      <p data-testid="label">{t("language.label")}</p>
      <button
        onClick={() => {
          setLanguage("ar");
          setLanguage("en");
        }}
      >
        switch
      </button>
    </>
  );
}

afterEach(() => {
  cleanup();
  localStorage.clear();
  document.documentElement.removeAttribute("lang");
  document.documentElement.removeAttribute("dir");
});

describe("I18nProvider", () => {
  it("ends on the last language picked when an earlier one loads later", async () => {
    localStorage.setItem("bv-lang", "de");
    render(
      <I18nProvider>
        <Harness />
      </I18nProvider>
    );

    await act(async () => {
      screen.getByRole("button").click();
      await loadLocale("ar");
      await new Promise((resolve) => setTimeout(resolve, 0));
    });

    expect(screen.getByTestId("lang").textContent).toBe("en");
    expect(screen.getByTestId("label").textContent).toBe("Language");
    expect(document.documentElement.getAttribute("dir")).toBe("ltr");
    expect(localStorage.getItem("bv-lang")).toBe("en");
  });
});
