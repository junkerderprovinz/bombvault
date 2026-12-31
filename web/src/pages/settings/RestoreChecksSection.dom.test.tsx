// @vitest-environment jsdom
// The dot of the start test leads to Trial restore while that hides the row.
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";

import { RestoreChecksSection } from "./RestoreChecksSection";
import type { Settings } from "../../lib/api";
import { en, type TranslationKey } from "../../lib/i18n";

function renderCard(over: Partial<Settings>) {
  const settings = {
    drillsEnabled: true,
    drillsSchedule: "weekly:sun 05:00",
    drillsSubsetPct: 5,
    offsiteDrillsEnabled: false,
    startTestEnabled: false,
    containersEnabled: true,
    vmsEnabled: false,
    drDrillTarget: "",
    drDrillTargetVm: "",
    tamperTestSchedule: "off",
    ...over,
  } as Settings;
  render(
    <RestoreChecksSection
      settings={settings}
      update={vi.fn()}
      tamperActive={false}
      containers={[]}
      vms={[]}
      t={(key: TranslationKey) => en[key]}
    />,
  );
}

const mark = () => document.querySelector('[data-new="start-test-dump"]');
const way = () => document.querySelector('[data-new-way="trial-restore"]');

afterEach(cleanup);

describe("the way to the start test", () => {
  it("ends at its row while the trial restore is on", () => {
    renderCard({});
    expect(mark()?.contains(screen.getByRole("switch", { name: en["settings.startTest"] }))).toBe(true);
    expect(way()).toBeNull();
  });

  it("goes over the plan of the trial restore while that is off", () => {
    renderCard({ drillsEnabled: false });
    expect(mark()).toBeNull();
    expect(way()?.querySelector("button")?.textContent).toContain(en["verify.trialRestore"]);
  });

  it("is missing without containers", () => {
    renderCard({ drillsEnabled: false, containersEnabled: false });
    expect(mark()).toBeNull();
    expect(way()).toBeNull();
  });
});
