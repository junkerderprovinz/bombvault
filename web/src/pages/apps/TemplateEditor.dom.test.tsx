// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { en, I18nProvider } from "../../lib/i18n";

const preview = vi.fn();

vi.mock("../../lib/api", () => ({
  listRepos: () => Promise.resolve({ ok: true, repos: [] }),
  getAndroidApps: () => Promise.resolve({ ok: true, apps: [] }),
  getAndroidLabels: () => Promise.resolve({ ok: true, labels: ["Banking", "work"] }),
  previewAndroidTemplate: (...args: unknown[]) => preview(...args),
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

  it("puts the chosen labels and days into the rule it saves", async () => {
    preview.mockResolvedValue({ ok: true, apps: [] });
    const onSave = vi.fn().mockResolvedValue(true);
    render(
      <I18nProvider>
        <TemplateEditor template={{ id: "", name: "Mine", select: { user: true }, parts: ["apk"], cadence: "off", keep: 3 }} onSave={onSave} onCancel={() => {}} />
      </I18nProvider>,
    );
    fireEvent.click(await screen.findByRole("checkbox", { name: "Banking" }));
    fireEvent.change(screen.getByLabelText(en["android.templates.ruleDays"]), { target: { value: "30" } });
    fireEvent.click(screen.getByRole("button", { name: en["android.templates.save"] }));
    await waitFor(() => expect(onSave).toHaveBeenCalled());
    expect(onSave.mock.calls[0][0].select).toMatchObject({ user: true, tags: ["Banking"], updatedWithinDays: 30 });
  });

  it("lists the apps the rule takes as it is edited", async () => {
    preview.mockResolvedValue({ ok: true, apps: [{ package: "org.example.mail", label: "Mail", system: false }] });
    render(
      <I18nProvider>
        <TemplateEditor template={{ id: "", name: "Mine", select: { user: true }, parts: ["apk"], cadence: "off", keep: 3 }} onSave={() => Promise.resolve(true)} onCancel={() => {}} />
      </I18nProvider>,
    );
    expect(await screen.findByText("Mail")).toBeTruthy();
    expect(preview).toHaveBeenCalledWith(expect.objectContaining({ user: true }));
  });

  it("says when no installed app fits the rule", async () => {
    preview.mockResolvedValue({ ok: true, apps: [] });
    render(
      <I18nProvider>
        <TemplateEditor template={{ id: "", name: "Mine", select: { user: true }, parts: ["apk"], cadence: "off", keep: 3 }} onSave={() => Promise.resolve(true)} onCancel={() => {}} />
      </I18nProvider>,
    );
    expect(await screen.findByText(en["android.templates.previewNone"])).toBeTruthy();
  });
  it("puts the chosen conditions into the template it saves", async () => {
    preview.mockResolvedValue({ ok: true, apps: [] });
    const onSave = vi.fn().mockResolvedValue(true);
    render(
      <I18nProvider>
        <TemplateEditor template={{ id: "", name: "Mine", select: { user: true }, parts: ["apk"], cadence: "off", keep: 3 }} onSave={onSave} onCancel={() => {}} />
      </I18nProvider>,
    );
    fireEvent.click(await screen.findByRole("switch", { name: en["android.cond.charging"] }));
    fireEvent.click(screen.getByRole("switch", { name: en["android.cond.wifi"] }));
    fireEvent.change(screen.getByLabelText(en["android.cond.battery"]), { target: { value: "55" } });
    fireEvent.click(screen.getByRole("button", { name: en["android.templates.save"] }));
    await waitFor(() => expect(onSave).toHaveBeenCalled());
    expect(onSave.mock.calls[0][0].conditions).toEqual({ charging: true, unmeteredWifi: true, minBattery: 55 });
  });

  it("shows the conditions a template already has", async () => {
    preview.mockResolvedValue({ ok: true, apps: [] });
    render(
      <I18nProvider>
        <TemplateEditor
          template={{ id: "t", name: "Mine", select: { user: true }, parts: ["apk"], cadence: "off", keep: 3, conditions: { idle: true } }}
          onSave={() => Promise.resolve(true)}
          onCancel={() => {}}
        />
      </I18nProvider>,
    );
    const idle = await screen.findByRole("switch", { name: en["android.cond.idle"] });
    expect(idle.getAttribute("aria-checked")).toBe("true");
  });
});
