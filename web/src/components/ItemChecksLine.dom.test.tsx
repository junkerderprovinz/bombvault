// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";

import { ItemChecksLine } from "./ItemChecksLine";
import type { StartTest } from "../lib/api";
import { I18nProvider } from "../lib/i18n";
import { ToastProvider } from "../lib/toast";

afterEach(cleanup);

const passed: StartTest = {
  targetId: "pg",
  container: "pg",
  at: Math.floor(Date.now() / 1000),
  ok: true,
  detail: "",
  method: "health",
  durationMs: 12000,
  trigger: "manual",
  dumpId: "",
};

function show(startTest: StartTest) {
  render(
    <I18nProvider>
      <ToastProvider>
        <ItemChecksLine checks={{ targetId: "pg", domain: "containers", name: "pg", startTest }} hasBackup startTest />
      </ToastProvider>
    </I18nProvider>
  );
}

it("says that the newest dump was loaded as well", () => {
  show({ ...passed, dumpId: "0123abcd" });
  expect(screen.getByText(/Healthcheck reported healthy · Newest database dump loaded · Took 12 seconds/)).toBeTruthy();
});

it("keeps quiet about dumps when the test loaded none", () => {
  show(passed);
  expect(screen.queryByText(/dump loaded/)).toBeNull();
});
