// @vitest-environment jsdom
// The card picks media servers by image name until the user chooses, and a
// choice has to stick: once saved without mediaServersAuto the backend stops
// guessing. The servers and the numbers rest while the throttle is off.
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { componentText } from "@glimstone/core";
import { I18nProvider, en } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";
import type { StreamingSettings } from "../../lib/api";

const saved: StreamingSettings[] = [];
let enabled = true;
let mediaServers = ["plex"];
let streamingNow = "";
let refuse = false;

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    getStreaming: () =>
      Promise.resolve({
        ok: true,
        settings: { enabled, mediaServers, mediaServersAuto: true, thresholdKiB: 250, limitKiB: 512, holdMin: 5 },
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

const servers = () => screen.getByRole("combobox", { name: en["streaming.servers"] }) as HTMLInputElement;

const cross = (server: string) => screen.getByRole("button", { name: componentText("en").multiSelect.remove(server) }) as HTMLButtonElement;

async function openList() {
  await act(async () => {
    fireEvent.click(servers());
  });
}

afterEach(() => {
  cleanup();
  mediaServers = ["plex"];
  saved.length = 0;
  enabled = true;
  streamingNow = "";
  refuse = false;
});

it("shows the media servers picked by image name inside the field that picks them", async () => {
  await renderCard();
  const field = servers().closest('[data-glim="MultiSelect"]');
  expect(field?.textContent).toContain("plex");
  expect(field?.textContent).not.toContain("jellyfin");
});

it("asks for media servers in the field while none is picked", async () => {
  mediaServers = [];
  await renderCard();
  expect(servers().placeholder).toBe(en["streaming.pick"]);
});

it("keeps a picked server that is no longer installed in the field, so it can be taken out", async () => {
  mediaServers = ["emby", "plex"];
  await renderCard();
  await act(async () => {
    fireEvent.click(cross(`emby (${en["containers.notInstalled"]})`));
  });
  expect(saved.at(-1)).toMatchObject({ mediaServers: ["plex"], mediaServersAuto: false });
});

it("shows the servers and the numbers at rest while the throttle is off", async () => {
  enabled = false;
  await renderCard();
  const controls = [
    servers(),
    cross("plex"),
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

it("shows both rates in KB/s and takes no rate below what the server accepts", async () => {
  await renderCard();
  const threshold = screen.getByRole("spinbutton", { name: en["streaming.threshold"] }) as HTMLInputElement;
  const limit = screen.getByRole("spinbutton", { name: en["streaming.limit"] }) as HTMLInputElement;
  const unitOf = (field: HTMLInputElement) => document.getElementById(field.getAttribute("aria-describedby")!)?.textContent;
  expect([threshold.value, unitOf(threshold)]).toEqual(["250", "KB/s"]);
  expect([limit.value, unitOf(limit)]).toEqual(["512", "KB/s"]);

  fireEvent.change(limit, { target: { value: "" } });
  fireEvent.blur(limit);
  expect(limit.value).toBe("1");
  fireEvent.change(threshold, { target: { value: "5" } });
  fireEvent.blur(threshold);
  expect(threshold.value).toBe("122");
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
  await openList();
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
  await openList();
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
  await openList();
  expect(screen.getByRole("option", { name: /plex/ }).getAttribute("aria-selected")).toBe("true");
  expect(screen.getByRole("option", { name: /jellyfin/ }).getAttribute("aria-selected")).toBe("false");
  expect(document.querySelector('input[type="checkbox"]')).toBeNull();
});
