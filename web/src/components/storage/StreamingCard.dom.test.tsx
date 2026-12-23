// @vitest-environment jsdom
// The card picks media servers by image name until the user chooses, and a
// choice has to stick: once saved without mediaServersAuto the backend stops
// guessing. The servers and the numbers rest while the throttle is off.
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { I18nProvider, en } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";
import type { StreamingSettings } from "../../lib/api";

const saved: StreamingSettings[] = [];
let enabled = true;
let streamingNow = "";
let refuse = false;

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    getStreaming: () =>
      Promise.resolve({
        ok: true,
        settings: { enabled, mediaServers: ["plex"], mediaServersAuto: true, thresholdMbit: 2, limitKiB: 512, holdMin: 5 },
        candidates: [
          { name: "jellyfin", image: "jellyfin/jellyfin", hostNetwork: true },
          { name: "plex", image: "plexinc/pms-docker", hostNetwork: false },
        ],
        streaming: streamingNow,
      }),
    setStreaming: (v: StreamingSettings) => {
      saved.push(v);
      return Promise.resolve(refuse ? { ok: false, error: "database is locked" } : { ok: true });
    },
  };
});

const { StreamingCard } = await import("./StreamingCard");

async function renderCard() {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <StreamingCard hueIndex={0} />
        </ToastProvider>
      </I18nProvider>
    );
  });
}

afterEach(() => {
  cleanup();
  saved.length = 0;
  enabled = true;
  streamingNow = "";
  refuse = false;
});

it("shows the media servers picked by image name", async () => {
  await renderCard();
  expect(screen.getByText("plex")).toBeTruthy();
  expect(screen.queryByText(en["streaming.none"])).toBeNull();
});

it("shows the servers and the numbers at rest while the throttle is off", async () => {
  enabled = false;
  await renderCard();
  expect(screen.getByText("plex")).toBeTruthy();
  const controls = [
    screen.getByRole("button", { name: en["streaming.pick"] }),
    screen.getByRole("button", { name: en["streaming.remove"].replace("{name}", "plex") }),
    ...screen.getAllByRole("spinbutton"),
  ] as (HTMLButtonElement | HTMLInputElement)[];
  expect(controls).toHaveLength(5);
  expect(controls.map((c) => c.disabled)).toEqual([true, true, true, true, true]);
});

it("frees the servers and the numbers while the throttle is on", async () => {
  await renderCard();
  const numbers = screen.getAllByRole("spinbutton") as HTMLInputElement[];
  expect(numbers.map((n) => n.disabled)).toEqual([false, false, false]);
});

it("switching the throttle on keeps the picked servers automatic", async () => {
  enabled = false;
  await renderCard();
  await act(async () => {
    fireEvent.click(screen.getByRole("switch", { name: new RegExp(en["streaming.toggle"]) }));
  });
  expect(saved).toHaveLength(1);
  expect(saved[0].enabled).toBe(true);
  expect(saved[0].mediaServersAuto).toBe(true);
});

it("choosing a server stores the list as a choice", async () => {
  await renderCard();
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: en["streaming.pick"] }));
  });
  const jellyfin = screen.getByRole("option", { name: /jellyfin/ });
  expect(jellyfin.textContent).toContain(en["streaming.hostNetwork"]);
  await act(async () => {
    fireEvent.click(jellyfin);
  });
  expect(saved.at(-1)).toMatchObject({ mediaServers: ["jellyfin", "plex"], mediaServersAuto: false });
});

it("names the server whose stream slows the copies", async () => {
  streamingNow = "plex";
  await renderCard();
  expect(screen.getByText(en["streaming.now"].replace("{name}", "plex"))).toBeTruthy();
});

it("takes back a server choice the server refused, so the next save leaves it out", async () => {
  await renderCard();
  refuse = true;
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: en["streaming.pick"] }));
  });
  await act(async () => {
    fireEvent.click(screen.getByRole("option", { name: /jellyfin/ }));
  });
  expect(screen.getByRole("option", { name: /jellyfin/ }).getAttribute("aria-selected")).toBe("false");
  refuse = false;
  await act(async () => {
    fireEvent.click(screen.getByRole("switch", { name: new RegExp(en["streaming.toggle"]) }));
  });
  expect(saved.at(-1)).toMatchObject({ enabled: false, mediaServers: ["plex"], mediaServersAuto: true });
});

it("marks the chosen servers in the list without a checkbox", async () => {
  await renderCard();
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: en["streaming.pick"] }));
  });
  expect(screen.getByRole("option", { name: /plex/ }).getAttribute("aria-selected")).toBe("true");
  expect(screen.getByRole("option", { name: /jellyfin/ }).getAttribute("aria-selected")).toBe("false");
  expect(document.querySelector('input[type="checkbox"]')).toBeNull();
});
