// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { I18nProvider, en } from "../../lib/i18n";
import { KeepCountFields } from "./keepFields";

afterEach(cleanup);

describe("KeepCountFields", () => {
  it("names the rhythm beside each count and its unit inside the field", () => {
    render(
      <I18nProvider>
        <KeepCountFields counts={[3, 7, 4, 6, 1]} disabled={false} onCommit={vi.fn()} />
      </I18nProvider>
    );
    for (const [label, unit] of [
      ["Daily", en["unitFields.unitDays"]],
      ["Weekly", en["unitFields.unitWeeks"]],
      ["Monthly", en["unitFields.unitMonths"]],
      ["Yearly", en["unitFields.unitYears"]],
    ]) {
      expect(screen.getByRole("spinbutton", { name: label, description: unit })).toBeTruthy();
    }
    expect(screen.getByRole("spinbutton", { name: en["storage.keep.count.last"], description: "" })).toBeTruthy();
  });
});
