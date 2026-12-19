// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { en, I18nProvider } from "../../lib/i18n";

vi.mock("../../lib/api", () => ({
  getAndroidTemplates: () =>
    Promise.resolve({
      ok: true,
      templates: [{ id: "mine", name: "Banking apps", select: { user: true, tags: ["Banking"], updatedWithinDays: 30 }, parts: ["apk", "data"], matches: 1, new: 0 }],
    }),
}));
vi.mock("../../lib/toast", () => ({ useToast: () => ({ push: vi.fn() }) }));

const { Templates } = await import("./Templates");

describe("Templates", () => {
  afterEach(cleanup);

  it("says that only the app itself runs without root and still lets it run", async () => {
    render(
      <I18nProvider>
        <Templates root={false} running={false} onStarted={() => {}} />
      </I18nProvider>,
    );
    expect(await screen.findByText(en["android.templates.needsRoot"])).toBeTruthy();
    expect((screen.getByRole("button", { name: en["android.templates.run"] }) as HTMLButtonElement).disabled).toBe(false);
  });

  it("shows the rule of a template as a sentence", async () => {
    render(
      <I18nProvider>
        <Templates root running={false} onStarted={() => {}} />
      </I18nProvider>,
    );
    expect(await screen.findByText("user apps with label Banking, updated in the last 30 days: App and Data")).toBeTruthy();
  });
});
