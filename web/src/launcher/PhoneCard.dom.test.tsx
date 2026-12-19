// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { Bridge, LauncherState, PhoneEngine, Request } from "./bridge";
import { Launcher } from "./Launcher";

afterEach(() => {
  cleanup();
  localStorage.clear();
  window.history.replaceState(null, "");
});

const app = { version: "10.9.4", versionCode: 100904, android: "15", model: "Pixel 8", deviceName: "" };

const idle: PhoneEngine = {
  supported: true,
  wanted: false,
  state: "off",
  files: false,
  battery: false,
  root: { offered: false, on: false, denied: false },
};

function open(phone: PhoneEngine | undefined) {
  const sent: Request[] = [];
  const state: LauncherState = { servers: [], group: { paired: false, connected: false }, camera: false, app, phone };
  const bridge: Bridge = {
    send: (req) => sent.push(req),
    listen(onState) {
      queueMicrotask(() => onState(state));
      return () => undefined;
    },
    activity: () => Promise.resolve({ status: 0, body: "refused" }),
    look: () => Promise.resolve({ status: 0, body: "refused" }),
    paste: () => Promise.resolve(""),
  };
  render(<Launcher bridge={bridge} />);
  return sent;
}

describe("the phone card", () => {
  it("is missing in an app without the engine", async () => {
    open({ ...idle, supported: false });
    await screen.findByText("No servers yet");
    expect(screen.queryByText("This phone")).toBeNull();
  });

  it("turns the engine on with its switch and cannot be opened while it is off", async () => {
    const sent = open(idle);
    expect(((await screen.findByText("This phone")).closest("button") as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(screen.getByRole("switch", { name: "Run BombVault on this phone" }));
    expect(sent).toContainEqual({ op: "phone", on: true });
  });

  it("shows where Shizuku stands beside the root switch", async () => {
    open({ ...idle, shizuku: "stopped" });
    expect(await screen.findByText("Shizuku")).toBeTruthy();
    expect(screen.getByText("Not running")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Allow" })).toBeNull();
  });

  it("offers a button to ask for Shizuku's permission and sends the request", async () => {
    const sent = open({ ...idle, shizuku: "needspermission" });
    fireEvent.click(await screen.findByRole("button", { name: "Allow" }));
    expect(sent).toContainEqual({ op: "phoneShizuku" });
  });

  it("says Shizuku is ready", async () => {
    open({ ...idle, shizuku: "ready" });
    expect(await screen.findByText("Ready")).toBeTruthy();
  });

  it("shows no Shizuku line for an app that does not report it", async () => {
    open(idle);
    await screen.findByText("This phone");
    expect(screen.queryByText("Shizuku")).toBeNull();
  });

  it("opens the phone's own BombVault once it runs", async () => {
    const sent = open({ ...idle, wanted: true, state: "running" });
    fireEvent.click((await screen.findByText("This phone")).closest("button") as HTMLButtonElement);
    expect(sent).toContainEqual({ op: "open", id: "phone" });
  });

  it("shows the root switch only on a phone that has su", async () => {
    const without = open(idle);
    await screen.findByText("This phone");
    expect(screen.queryByRole("switch", { name: "Use root" })).toBeNull();
    expect(without).toEqual([{ op: "state" }]);
    cleanup();
    const sent = open({ ...idle, root: { offered: true, on: false, denied: false } });
    fireEvent.click(await screen.findByRole("switch", { name: "Use root" }));
    expect(sent).toContainEqual({ op: "phoneRoot", on: true });
  });

  it("sends the person to Android's pages for files and battery", async () => {
    const sent = open(idle);
    fireEvent.click(await screen.findByRole("switch", { name: "Access to all files" }));
    fireEvent.click(screen.getByRole("switch", { name: "Run in the background" }));
    expect(sent).toContainEqual({ op: "phoneFiles" });
    expect(sent).toContainEqual({ op: "phoneBattery" });
  });
});
