// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { en } from "../../lib/i18n";

const setStartTestOff = vi.fn((..._a: unknown[]) => Promise.resolve({ ok: true } as { ok: boolean; error?: string }));

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return { ...actual, setStartTestOff: (...a: unknown[]) => setStartTestOff(...a) };
});

const push = vi.fn();
vi.mock("../../lib/toast", () => ({ useToast: () => ({ push }) }));

const { StartTestOffRow } = await import("./StartTestOffRow");

const t = ((k: string) => en[k as keyof typeof en] ?? k) as never;

function toggle() {
  return screen.getByRole("switch", { name: en["settings.startTestOff"] });
}

beforeEach(() => {
  setStartTestOff.mockClear();
  push.mockClear();
});
afterEach(cleanup);

describe("StartTestOffRow", () => {
  it("shows the switch off for an entry that takes part in start tests", () => {
    render(<StartTestOffRow name="immich" initial={false} t={t} />);
    expect(toggle().getAttribute("aria-checked")).toBe("false");
  });

  it("shows the switch on for an entry that is left out", () => {
    render(<StartTestOffRow name="immich" initial t={t} />);
    expect(toggle().getAttribute("aria-checked")).toBe("true");
  });

  it("leaves the entry out of start tests when the switch is turned on", async () => {
    render(<StartTestOffRow name="immich" initial={false} t={t} />);
    await act(async () => {
      fireEvent.click(toggle());
    });
    await waitFor(() => expect(setStartTestOff).toHaveBeenCalledWith("immich", true));
    expect(toggle().getAttribute("aria-checked")).toBe("true");
  });

  it("keeps the old position and says so when saving fails", async () => {
    setStartTestOff.mockResolvedValueOnce({ ok: false, error: "disk full" });
    render(<StartTestOffRow name="immich" initial={false} t={t} />);
    await act(async () => {
      fireEvent.click(toggle());
    });
    await waitFor(() => expect(push).toHaveBeenCalledWith("disk full", "fail"));
    expect(toggle().getAttribute("aria-checked")).toBe("false");
  });
});
