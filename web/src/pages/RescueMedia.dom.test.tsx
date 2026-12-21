// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import type { RescueMedia } from "../lib/disks";
import { I18nProvider, en } from "../lib/i18n";
import { ToastProvider } from "../lib/toast";

const MEDIA: RescueMedia = {
  version: "1.4.0",
  isoBytes: 700_000_000,
  downloaded: true,
  sha256: "ab",
  sticks: [{ id: "s1", model: "SanDisk Ultra", bytes: 32_000_000_000, where: "F:" }],
};

const written: string[] = [];

vi.mock("../lib/disks", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/disks")>()),
  rescueMedia: () => Promise.resolve({ ok: true, media: MEDIA }),
  rescueJob: () => new Promise(() => undefined),
  writeRescue: (stick: string) => {
    written.push(stick);
    return Promise.resolve({ ok: true, job: { phase: "write", done: 0 } });
  },
}));

const { RescueMediaPage } = await import("./RescueMedia");

async function show() {
  await act(async () => {
    render(
      <MemoryRouter>
        <I18nProvider>
          <ToastProvider>
            <RescueMediaPage />
          </ToastProvider>
        </I18nProvider>
      </MemoryRouter>
    );
  });
}

afterEach(() => {
  cleanup();
  written.length = 0;
});

describe("the rescue stick", () => {
  it("is written only on a second press, after naming the stick it erases", async () => {
    await show();
    fireEvent.click(screen.getByRole("button", { name: en["rescue.media.write"] }));
    expect(written).toEqual([]);
    expect(screen.getByText(en["rescue.media.writeWarn"].replace("{stick}", "SanDisk Ultra (F:)"))).toBeTruthy();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["rescue.media.overwriteAsk"] }));
    });
    expect(written).toEqual(["s1"]);
  });
});
