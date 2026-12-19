// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { en, I18nProvider } from "../../lib/i18n";

vi.mock("../../lib/api", () => ({
  listRepos: () => Promise.resolve({ ok: true, repos: [] }),
  getAndroidApps: () => Promise.resolve({ ok: true, apps: [] }),
}));

import { TemplateEditor } from "./TemplateEditor";

describe("TemplateEditor", () => {
  afterEach(cleanup);

  it("names the folders' repository for an empty repository choice", async () => {
    render(
      <I18nProvider>
        <TemplateEditor
          template={{ id: "t1", name: "Mine", select: {}, parts: ["apk"], cadence: "off", keep: 3 }}
          onSave={() => Promise.resolve(true)}
          onCancel={() => {}}
        />
      </I18nProvider>,
    );
    expect(await screen.findByText(en["android.templates.repoEmpty"])).toBeTruthy();
    const label = screen.getByText(en["zfs.repo"]).parentElement!;
    const tip = label.querySelector("[aria-label]")?.getAttribute("aria-label") ?? "";
    expect(tip).toContain(en["android.templates.repoHint"]);
    expect(tip).not.toContain("ZFS");
  });
});
