// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { I18nProvider, useT } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";
import { useRcloneRemotes } from "../../lib/useRcloneRemotes";

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  getRclone: vi.fn(),
  removeRcloneRemote: vi.fn(),
}));

const api = await import("../../lib/api");
const getRclone = vi.mocked(api.getRclone);
const removeRcloneRemote = vi.mocked(api.removeRcloneRemote);
const { OwnRcloneWindow } = await import("./OwnRcloneWindow");
const { RcloneCard } = await import("../../pages/settings/RcloneCard");

const USED_BY = {
  b2: [],
  nas: [
    { id: "destination:box", name: "Box" },
    { id: "remote:secret", name: "secret" },
  ],
};

function Window() {
  const { remotes, refresh } = useRcloneRemotes();
  return <OwnRcloneWindow remotes={remotes} onChanged={refresh} onBack={() => {}} onClose={() => {}} />;
}

function EmergencyCard() {
  return <RcloneCard t={useT().t} nested />;
}

function row(name: string): HTMLElement {
  return screen.getByText(name).closest("li")!;
}

function button(name: string): HTMLButtonElement {
  return within(row(name)).getByRole("button") as HTMLButtonElement;
}

async function press(name: string) {
  await act(async () => {
    fireEvent.click(button(name));
  });
}

beforeEach(() => {
  getRclone.mockResolvedValue({ ok: true, remotes: ["b2", "nas"], usedBy: USED_BY });
  removeRcloneRemote.mockResolvedValue({ ok: true });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe.each([
  ["the window for an own configuration", Window],
  ["the card of the emergency page", EmergencyCard],
])("the remotes in %s", (_, Place) => {
  beforeEach(async () => {
    await act(async () => {
      render(
        <I18nProvider>
          <ToastProvider>
            <Place />
          </ToastProvider>
        </I18nProvider>
      );
    });
  });

  it("deletes an unused remote on the second press, says so and leaves it out", async () => {
    expect(button("b2").textContent).toBe("Delete");
    await press("b2");
    expect(removeRcloneRemote).not.toHaveBeenCalled();
    expect(button("b2").textContent).toBe("Really delete?");

    getRclone.mockResolvedValue({ ok: true, remotes: ["nas"], usedBy: { nas: USED_BY.nas } });
    await press("b2");

    expect(removeRcloneRemote).toHaveBeenCalledExactlyOnceWith("b2");
    expect(screen.getByText("Remote b2 deleted")).toBeTruthy();
    expect(screen.queryByText("b2")).toBeNull();
  });

  it("blocks the button of a remote in use and names its users", async () => {
    expect(within(row("nas")).getByText("Used by Box and secret")).toBeTruthy();
    expect(button("nas").disabled).toBe(true);
    expect(within(row("b2")).queryByText(/^Used by/)).toBeNull();
    expect(button("b2").disabled).toBe(false);
  });

  it("shows why a remote was kept, shakes its button and leaves it in the list", async () => {
    removeRcloneRemote.mockResolvedValue({ ok: false, error: "b2 is still used by Tower" });
    await press("b2");
    await press("b2");

    expect(screen.getByText("b2 is still used by Tower")).toBeTruthy();
    expect(button("b2").className).toContain("glim-shake");
    expect(button("b2").disabled).toBe(false);
  });
});
