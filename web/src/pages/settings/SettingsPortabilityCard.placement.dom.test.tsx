// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { ImportSettingsSummary } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { renderWithProviders, targetPreview } from "../../lib/placement.testsupport";
import { COPIES } from "./copies.testsupport";

const fake = await vi.hoisted(async () => (await import("../../lib/placement.testsupport")).createPlacementApi());
const file = vi.hoisted(() => ({ summary: null as unknown }));

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  ...fake.api,
  importSettingsPreview: () => Promise.resolve({ ok: true, summary: file.summary }),
}));

const { SettingsPortabilityCard } = await import("./SettingsPortabilityCard");
const { subscribePlacement } = await import("../../lib/placementEvents");

function summary(over: Partial<ImportSettingsSummary>): ImportSettingsSummary {
  return {
    schemaVersion: 1,
    exportedAt: "2026-09-18T10:00:00Z",
    appVersion: "v8.12.0",
    offsiteTargets: 2,
    namedRepos: 1,
    destinations: null,
    credentials: { present: false, cloud: false, rclone: false, notify: false },
    settingsGroups: [],
    placementDefaults: 3,
    copyRules: null,
    newTargets: [],
    ...over,
  };
}

const hetzner = {
  id: "t-new",
  domain: "vms" as const,
  name: "Hetzner",
  preview: targetPreview({ formerlyExcluded: [{ identity: "vm:win11", skip: ["t-b2"] }] }),
};

function Harness({ applyImport }: { applyImport: (text: string) => Promise<{ ok: boolean }> }) {
  const { t } = useT();
  return <SettingsPortabilityCard t={t} applyImport={applyImport} credentials onCredentials={() => {}} {...COPIES} />;
}

async function pickFile(applyImport = vi.fn(async () => ({ ok: true }))) {
  renderWithProviders(<Harness applyImport={applyImport} />);
  const input = document.querySelector('input[type="file"]') as HTMLInputElement;
  await act(async () => {
    fireEvent.change(input, { target: { files: [{ text: () => Promise.resolve("{}") }] } });
  });
  return applyImport;
}

function valueOf(label: string): string | null | undefined {
  return screen.getByText(label).closest("[data-search-row]")?.lastElementChild?.textContent;
}

describe("the import preview and placement", () => {
  beforeEach(() => fake.reset());
  afterEach(cleanup);

  it("counts the defaults and rules of the file, or says it carries none", async () => {
    file.summary = summary({});
    await pickFile();
    expect(valueOf("Placement defaults")).toBe("3");
    expect(valueOf("Copy rules")).toBe("not in the file, stays as it is");
  });

  it("names the sections whose links to gone storage locations the import leaves out", async () => {
    file.summary = summary({
      leftOut: [
        { domain: "containers", kind: "copy", id: "t-gone" },
        { domain: "files", kind: "home", id: "r-gone" },
        { domain: "containers", kind: "copy", id: "t-gone-too" },
      ],
    });
    await pickFile();
    expect(
      screen.getByText("In Containers and Folders, the file still links to storage locations that are gone. The import leaves those links out.")
    ).toBeTruthy();
  });

  it("says nothing about left-out links when the file has none", async () => {
    file.summary = summary({});
    await pickFile();
    expect(screen.queryByText(/leaves those links out/)).toBeNull();
  });

  it("asks what each new target receives and writes the ticked exclusions after the import", async () => {
    file.summary = summary({ newTargets: [hetzner] });
    const seen = vi.fn();
    const off = subscribePlacement(seen);
    const applyImport = await pickFile();
    const block = screen.getByText("New target Hetzner for VMs").parentElement as HTMLElement;
    expect(block.textContent).toContain("Items: 15");
    expect(block.textContent).not.toContain("project folders");
    fireEvent.click(within(block).getByRole("switch", { name: "Leave these out here too" }));
    fireEvent.click(screen.getByRole("button", { name: "Replace settings" }));
    fireEvent.click(screen.getByRole("button", { name: "Really overwrite?" }));
    await waitFor(() =>
      expect(fake.callsTo("excludeFromTarget")).toEqual([
        [{ domain: "vms", targetId: "t-new", identities: ["vm:win11"], default: false }],
      ])
    );
    expect(applyImport).toHaveBeenCalledTimes(1);
    expect(seen).toHaveBeenCalledTimes(1);
    off();
  });

  it("writes no exclusion nobody ticked", async () => {
    file.summary = summary({ newTargets: [hetzner], placementDefaults: null });
    const applyImport = await pickFile();
    fireEvent.click(screen.getByRole("button", { name: "Replace settings" }));
    fireEvent.click(screen.getByRole("button", { name: "Really overwrite?" }));
    await waitFor(() => expect(applyImport).toHaveBeenCalledTimes(1));
    expect(fake.callsTo("excludeFromTarget")).toEqual([]);
  });
});
