// @vitest-environment jsdom
// The window behind a phone's card changes when the phone backs up and what
// goes in. The phone fetches the change itself, so the window also says
// whether it waits, was taken over or was left out.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";

import { ApiError, PHONE_PLAN_MOVED, type PhonePlan, type PhonePlanSettings } from "../../lib/api";
import { I18nProvider, countText, en } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";
import { NOW_S } from "./instances.testsupport";
import type { Instance } from "./instancesModel";
import { PhonePlanWindow } from "./PhonePlanWindow";

let plan: PhonePlan | null;
let refusal: Error | null;
const wanted: [string, string, PhonePlanSettings][] = [];
const withdrawn: string[] = [];

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  getPhonePlan: () => Promise.resolve({ ok: true, plan }),
  wantPhonePlan: (id: string, state: string, settings: PhonePlanSettings) => {
    if (refusal) return Promise.reject(refusal);
    wanted.push([id, state, settings]);
    plan = { ...plan!, wanted: { at: NOW_S, settings } };
    return Promise.resolve({ ok: true });
  },
  withdrawPhonePlan: (id: string) => {
    withdrawn.push(id);
    plan = { ...plan!, wanted: null };
    return Promise.resolve({ ok: true });
  },
}));

const SETTINGS: PhonePlanSettings = {
  on: true,
  cadence: "daily 03:00",
  onlyWifi: true,
  onlyCharging: false,
  minBattery: 20,
  excluded: ["org.maps"],
  folders: ["DCIM"],
  records: ["contacts"],
  accounts: [],
  wifi: false,
  plans: [{ id: "photos", cadence: "hours 6" }],
};

function phonePlan(over: Partial<PhonePlan> = {}): PhonePlan {
  return {
    state: "s1",
    settings: SETTINGS,
    choices: {
      apps: [
        { package: "org.chat", label: "Chat" },
        { package: "org.maps", label: "Maps" },
        { package: "org.notes", label: "Notes" },
      ],
      folders: ["DCIM", "Documents"],
      records: ["sms", "contacts"],
      accounts: ["contacts"],
      wifi: false,
      plans: [{ id: "photos", name: "Photos" }],
    },
    reportedAt: NOW_S - 300,
    wanted: null,
    outcome: null,
    ...over,
  };
}

async function open() {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <PhonePlanWindow instance={{ memberId: "m3", name: "Pixel 8" } as Instance} onClose={() => undefined} />
        </ToastProvider>
      </I18nProvider>,
    );
  });
}

const press = (el: HTMLElement) => act(async () => void fireEvent.click(el));
const button = (name: string) => screen.getByRole<HTMLButtonElement>("button", { name });
const selection = () => press(screen.getByRole("tab", { name: en["phonePlan.what"] }));

beforeEach(() => {
  plan = phonePlan();
  refusal = null;
  wanted.length = withdrawn.length = 0;
});
afterEach(cleanup);

it("says where to allow it on a phone that has not agreed", async () => {
  plan = null;
  await open();
  expect(screen.getByText(en["phonePlan.offTitle"])).toBeTruthy();
  expect(screen.getByRole("img", { name: en["phonePlan.offHint"] })).toBeTruthy();
  expect(screen.queryByRole("tab")).toBeNull();
  expect(screen.queryByRole("button", { name: en["settings.save"] })).toBeNull();
});

it("shows the plans of the phone and when it last got in touch", async () => {
  await open();
  const dialog = screen.getByRole("dialog");
  expect(dialog.textContent).toContain(en["phonePlan.heard"].replace("{when}", countText(en["time.minutesAgo"], "en", 5)));
  expect(within(dialog).getByRole("button", { name: /Regular backup/ }).textContent).toContain("daily at 3:00");
  expect(within(dialog).getByRole("button", { name: /Photos/ }).textContent).toContain(countText(en["cadence.fmtEveryHours"], "en", 6));
  expect(button(en["settings.save"]).disabled).toBe(true);
});

it("keeps the status line empty while the phone has nothing to report", async () => {
  await open();
  expect(within(screen.getByRole("dialog")).getByRole("status").childElementCount).toBe(0);
});

it("changes how many hours lie between two runs", async () => {
  await open();
  await press(screen.getByRole("button", { name: /Photos/ }));
  await act(async () => void fireEvent.change(screen.getByRole("spinbutton", { name: en["cadence.every"] }), { target: { value: "8" } }));
  await press(button(en["settings.save"]));
  expect(wanted[0][2].plans).toEqual([{ id: "photos", cadence: "hours 8" }]);
});

it("keeps a changed condition for the phone to fetch", async () => {
  await open();
  await press(screen.getByRole("switch", { name: en["android.cond.charging"] }));
  await press(button(en["settings.save"]));
  expect(wanted).toEqual([["m3", "s1", { ...SETTINGS, onlyCharging: true }]]);
  expect(screen.getByText(en["phonePlan.waiting"])).toBeTruthy();
  expect(screen.getByRole("switch", { name: en["android.cond.charging"] }).getAttribute("aria-checked")).toBe("true");
});

it("draws the battery level as a field of its own", async () => {
  await open();
  expect(screen.getByLabelText(en["android.cond.battery"]).className).toContain("glim-field-focus");
});

it("ticks the apps that go in and sends the ones left out", async () => {
  await open();
  await selection();
  const app = (name: string) => screen.getByRole("checkbox", { name });
  expect(["Chat", "Maps", "Notes"].map((name) => app(name).getAttribute("aria-checked"))).toEqual(["true", "false", "true"]);
  await press(app("Chat"));
  await press(app("Maps"));
  await press(app("Documents"));
  await press(screen.getByRole("switch", { name: en["phonePlan.sms"] }));
  await press(button(en["settings.save"]));
  expect(wanted[0][2]).toEqual({ ...SETTINGS, excluded: ["org.chat"], folders: ["DCIM", "Documents"], records: ["contacts", "sms"] });
});

it("selects only the apps the search shows", async () => {
  await open();
  await selection();
  await act(async () => void fireEvent.change(screen.getByRole("searchbox"), { target: { value: "ma" } }));
  await press(screen.getByRole("checkbox", { name: en["android.apps.selectAll"] }));
  await press(screen.getByRole("switch", { name: en["phonePlan.sms"] }));
  await press(button(en["settings.save"]));
  expect(wanted[0][2].excluded).toEqual([]);
});

it("takes back a change the phone has not fetched", async () => {
  plan = phonePlan({ wanted: { at: NOW_S - 60, settings: { ...SETTINGS, onlyCharging: true } } });
  await open();
  await press(button(en["phonePlan.withdraw"]));
  expect(withdrawn).toEqual(["m3"]);
  expect(screen.queryByText(en["phonePlan.waiting"])).toBeNull();
  expect(screen.getByRole("switch", { name: en["android.cond.charging"] }).getAttribute("aria-checked")).toBe("false");
});

it.each([
  ["taken", undefined, "phonePlan.taken"],
  ["refused", "changed", "phonePlan.refusedChanged"],
  ["refused", "missing", "phonePlan.refusedMissing"],
  ["refused", "fields", "phonePlan.refused"],
] as const)("says what became of a change that was %s (%s)", async (result, reason, key) => {
  plan = phonePlan({ outcome: { result, reason, at: NOW_S - 60 } });
  await open();
  expect(screen.getByText(en[key])).toBeTruthy();
});

it("names what waits for a permission on the phone", async () => {
  plan = phonePlan({ needs: ["sms", "files"] });
  await open();
  expect(screen.getByText(en["phonePlan.needs"].replace("{list}", `${en["phonePlan.sms"]} and ${en["nav.files"]}`))).toBeTruthy();
});

it("starts over from the phone's newer settings when they moved on meanwhile", async () => {
  await open();
  await press(screen.getByRole("switch", { name: en["android.cond.charging"] }));
  refusal = new ApiError(409, "moved", PHONE_PLAN_MOVED);
  plan = phonePlan({ state: "s2", settings: { ...SETTINGS, onlyWifi: false } });
  await press(button(en["settings.save"]));
  expect(screen.getByText(en["phonePlan.moved"])).toBeTruthy();
  expect(screen.getByRole("switch", { name: en["android.cond.charging"] }).getAttribute("aria-checked")).toBe("false");
  expect(screen.getByRole("switch", { name: en["android.cond.wifi"] }).getAttribute("aria-checked")).toBe("false");
});
