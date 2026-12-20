// @vitest-environment jsdom
// The Instances page of the desktop app: this computer and the server it joined.
import { relayCardText } from "@glimstone/core/relayCardTexts";
import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, expect, it, vi } from "vitest";
import type { GroupMember, GroupState } from "../../lib/api";
import { I18nProvider, en } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";
import { ComputerInstances } from "./ComputerInstances";
import { groupMember } from "./instances.testsupport";

let server: GroupMember;

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  getGroup: () => Promise.resolve({ ok: true, active: true, members: [server] } as Partial<GroupState>),
  getHealth: () => Promise.resolve({ ok: true, version: "v10.9.4" }),
  getStatus: () => Promise.resolve({ ok: true, domains: [] }),
}));

afterEach(cleanup);

it("names the kind of both and the way to the server as the pairing page does", async () => {
  server = groupMember({ name: "Tower", direct: false, relay: true, deployment: "container" });
  render(
    <MemoryRouter>
      <I18nProvider>
        <ToastProvider>
          <ComputerInstances name="archlinux" />
        </ToastProvider>
      </I18nProvider>
    </MemoryRouter>
  );
  expect(await screen.findByText(relayCardText("en").viaRelay)).toBeTruthy();
  const kinds = [...document.querySelectorAll("[data-card-kind]")].map((k) => k.textContent);
  expect(kinds).toEqual([en["mcp.kindDesktop"], en["entry.settings.container"]]);
});
