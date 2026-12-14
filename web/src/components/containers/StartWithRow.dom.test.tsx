// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { Container } from "../../lib/api";
import { en } from "../../lib/i18n";

const setStartWith = vi.fn((..._a: unknown[]) => Promise.resolve({ ok: true } as { ok: boolean; error?: string }));

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return { ...actual, setStartWith: (...a: unknown[]) => setStartWith(...a) };
});

const push = vi.fn();
vi.mock("../../lib/toast", () => ({ useToast: () => ({ push }) }));

const { StartWithRow } = await import("./StartWithRow");

const t = ((k: string) => en[k as keyof typeof en] ?? k) as never;

function container(name: string, lastBackup: number | null, self = false): Container {
  return { name, lastBackup, self } as Container;
}

const containers = [
  container("immich", 100),
  container("immich_postgres", 100),
  container("immich_redis", null),
  container("BombVault", 100, true),
  container("alpha", 50),
];

function openPicker() {
  fireEvent.click(screen.getByRole("button", { name: en["settings.startWith"] }));
}

beforeEach(() => {
  setStartWith.mockClear();
  push.mockClear();
});
afterEach(cleanup);

describe("StartWithRow", () => {
  it("offers only the other containers that have a backup", () => {
    render(<StartWithRow name="immich" initial={[]} containers={containers} t={t} />);
    openPicker();
    const options = screen.getAllByRole("option").map((o) => o.textContent);
    expect(options).toEqual(["alpha", "immich_postgres"]);
  });

  it("saves a picked container as a companion", async () => {
    render(<StartWithRow name="immich" initial={[]} containers={containers} t={t} />);
    openPicker();
    await act(async () => {
      fireEvent.click(screen.getByRole("option", { name: "immich_postgres" }));
    });
    await waitFor(() => expect(setStartWith).toHaveBeenCalledWith("immich", ["immich_postgres"]));
    expect(screen.getByRole("option", { name: "immich_postgres" }).getAttribute("aria-selected")).toBe("true");
  });

  it("keeps a saved companion without a backup and says it has none", () => {
    render(<StartWithRow name="immich" initial={["immich_redis"]} containers={containers} t={t} />);
    expect(screen.getByText(en["settings.startWithNoBackup"])).toBeTruthy();
    expect(screen.getByRole("button", { name: en["stophook.remove"].replace("{name}", "immich_redis") })).toBeTruthy();
  });

  it("takes the pick back and says so when saving fails", async () => {
    setStartWith.mockResolvedValueOnce({ ok: false, error: "disk full" });
    render(<StartWithRow name="immich" initial={[]} containers={containers} t={t} />);
    openPicker();
    await act(async () => {
      fireEvent.click(screen.getByRole("option", { name: "immich_postgres" }));
    });
    await waitFor(() => expect(push).toHaveBeenCalledWith("disk full", "fail"));
    expect(screen.getByRole("option", { name: "immich_postgres" }).getAttribute("aria-selected")).toBe("false");
  });
});
