// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { I18nProvider } from "../../lib/i18n";
import type { AndroidRun } from "../../lib/api";
import { RunLine } from "./RunLine";

const ended: AndroidRun = { running: false, kind: "restore", total: 2, done: 2, fresh: 0, errors: [], installs: 0 };

function mount(run: AndroidRun) {
  render(
    <I18nProvider>
      <RunLine run={run} />
    </I18nProvider>,
  );
}

describe("RunLine", () => {
  afterEach(cleanup);

  it("tells how many apps wait for the person to confirm the install", () => {
    mount({ ...ended, installs: 2 });
    expect(screen.getByText("2 apps wait to be installed. Android asks you to confirm each one.")).toBeTruthy();
  });

  it("speaks of a single app when one waits", () => {
    mount({ ...ended, installs: 1 });
    expect(screen.getByText("1 app waits to be installed. Android asks you to confirm it.")).toBeTruthy();
  });

  it("lists what the run left out", () => {
    mount({ ...ended, notes: ["Notes: skipped permissions the installed app does not declare: CAMERA"] });
    expect(screen.getByText("Notes: skipped permissions the installed app does not declare: CAMERA")).toBeTruthy();
  });

  it("says nothing about installs when none wait", () => {
    mount(ended);
    expect(screen.queryByText(/wait to be installed/)).toBeNull();
  });
});
