// @vitest-environment jsdom
// The upkeep of the shared repository this server holds: its last passes, a
// tidy-up started at once and a rule of its own. A repository this server only
// copies into shows nothing here.
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { I18nProvider, useT } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";
import type { SharedUpkeep, SharedUpkeepRules } from "../../lib/api";

const owned: SharedUpkeep = {
  id: "sr1",
  location: "/mnt/user/shared",
  role: "owner",
  members: [
    { host: "bv-0123456789ab", name: "Tower" },
    { host: "bv-ba9876543210", name: "Cube" },
  ],
  rules: {
    keep: { keepLast: 0, keepDaily: 0, keepWeekly: 0, keepMonthly: 0, keepYearly: 0 },
    keepSet: false,
    pruneCadence: "weekly sun 03:00",
    pruneHours: 6,
    maxUnused: 5,
    checkSubset: 5,
  },
  forget: { at: 1_700_000_000, forgotten: 3, skipped: ["Cube"] },
  prune: { at: 1_700_000_000, seconds: 125, postponed: [], checked: true },
  nextWindow: 1_700_500_000,
  running: false,
};

let repos: SharedUpkeep[] = [];
const saved: { id: string; rules: SharedUpkeepRules }[] = [];
const runs: string[] = [];

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    getSharedUpkeep: () => Promise.resolve({ ok: true, repos }),
    setSharedUpkeepRules: (id: string, rules: SharedUpkeepRules) => {
      saved.push({ id, rules });
      return Promise.resolve({ ok: true });
    },
    runSharedUpkeep: (id: string) => {
      runs.push(id);
      return Promise.resolve({ ok: true });
    },
  };
});

const { SharedUpkeepSection, useSharedUpkeep } = await import("./SharedUpkeepSection");

function Shown() {
  const { t } = useT();
  return <SharedUpkeepSection t={t} {...useSharedUpkeep(t, "sr1")} />;
}

async function show(list: SharedUpkeep[]) {
  repos = list;
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <Shown />
        </ToastProvider>
      </I18nProvider>,
    );
  });
}

afterEach(() => {
  cleanup();
  saved.length = 0;
  runs.length = 0;
});

describe("SharedUpkeepSection", () => {
  it("says how the last passes went", async () => {
    await show([owned]);
    expect(screen.getByText(/Kept every backup of Cube/)).toBeTruthy();
    expect(screen.getByText("The check after it found no errors.")).toBeTruthy();
    expect(document.querySelector('[data-new="shared-upkeep"]')).not.toBeNull();
  });

  it("shows nothing for a repository this server only copies into", async () => {
    await show([{ ...owned, role: "member", rules: undefined }]);
    expect(document.querySelector('[data-new="shared-upkeep"]')).toBeNull();
  });

  it("shows only the repository it was asked for", async () => {
    await show([{ ...owned, id: "sr2" }]);
    expect(document.querySelector('[data-new="shared-upkeep"]')).toBeNull();
  });

  it("starts a tidy-up at once", async () => {
    await show([owned]);
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Tidy up now" }));
    });
    expect(runs).toEqual(["sr1"]);
  });

  it("gives the repository a rule of its own", async () => {
    await show([owned]);
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Set a rule of its own" }));
    });
    expect(saved).toEqual([{ id: "sr1", rules: { ...owned.rules, keepSet: true } }]);
  });

  it("names the members still copying when the tidy-up moved on", async () => {
    await show([{ ...owned, prune: { at: 1_700_000_000, seconds: 0, postponed: ["Cube"], checked: false } }]);
    expect(screen.getByText(/still copying: Cube/)).toBeTruthy();
  });
});
