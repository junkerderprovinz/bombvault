// @vitest-environment jsdom
// The receiving server's window: the form sends what was entered and the
// window shows the outsider's password once afterwards; a partner's login can
// be revoked with a second press. Opened because something needs a receiving
// server, it starts with the form and says on closing whether one runs.
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { I18nProvider, en, useT } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";
import { RECEIVER_TEMPLATE_URL, type ReceiverServer, type ReceiverServerInput } from "../../lib/api";

const server: ReceiverServer = {
  containerName: "rest-server",
  folder: "user/restic",
  hostPath: "/mnt/user/restic",
  port: 8001,
  user: "vault-box",
  host: "",
  url: "http://192.168.1.20:8001",
  createdAt: 1,
  present: true,
  check: "protected",
  checkDetail: "",
  checkedAt: 0,
  logins: [],
};

const withPartners: ReceiverServer = {
  ...server,
  logins: [
    { memberId: "m-attic", name: "attic", user: "attic-login", createdAt: 1_700_000_000 },
    { memberId: "m-barn", name: "barn", user: "barn-login", createdAt: 1_700_000_000 },
  ],
};

let initial: ReceiverServer | null = null;
let grouped = true;
const sent: ReceiverServerInput[] = [];
const revoked: string[] = [];
const hosts: string[] = [];
const nodeAddresses: string[] = [];
let forgotten = 0;

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    getReceiverServer: () => Promise.resolve({ ok: true, server: initial, defaultPort: 8000, hostMountRoot: "/host/user" }),
    getGroup: () => Promise.resolve({ ok: true, active: grouped, members: [], away: [], settling: false }),
    setUpReceiverServer: (input: ReceiverServerInput) => {
      sent.push(input);
      return Promise.resolve({ ok: true, server: { ...server, port: input.port }, password: "one-time-pw", template: "download" });
    },
    forgetReceiverServer: () => {
      forgotten++;
      return Promise.resolve({ ok: true });
    },
    setReceiverServerHost: (host: string) => {
      hosts.push(host);
      return Promise.resolve({ ok: true, server: { ...server, host, url: `http://${host}:8001`, needsHost: false } });
    },
    setReceiverNodeAddress: (url: string) => {
      nodeAddresses.push(url);
      return Promise.resolve({ ok: true, nodeUrl: url });
    },
    revokeReceiverLogin: (memberId: string) => {
      revoked.push(memberId);
      return Promise.resolve({ ok: true, server: { ...withPartners, logins: withPartners.logins.filter((l) => l.memberId !== memberId) } });
    },
  };
});

const { ReceiverServerWindow } = await import("./ReceiverServerWindow");

const closed: boolean[] = [];

function Opened({ lead }: { lead?: string }) {
  const { t } = useT();
  return <ReceiverServerWindow t={t} lead={lead} onClose={(running) => closed.push(running)} />;
}

async function renderWindow(lead?: string) {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <Opened lead={lead} />
        </ToastProvider>
      </I18nProvider>,
    );
  });
}

const openSettings = () => fireEvent.click(screen.getByRole("tab", { name: en["nav.settings"] }));

afterEach(() => {
  cleanup();
  initial = null;
  grouped = true;
  sent.length = 0;
  revoked.length = 0;
  hosts.length = 0;
  nodeAddresses.length = 0;
  closed.length = 0;
  forgotten = 0;
});

describe("ReceiverServerWindow", () => {
  it("sets up a receiver from the form and shows the outsider's password once", async () => {
    await renderWindow();

    fireEvent.click(screen.getByRole("button", { name: en["receiver.server.setUp"] }));
    expect(screen.getByRole("dialog", { name: en["receiver.server.setUp"] })).toBeTruthy();
    const start = screen.getByRole("button", { name: en["receiver.server.start"] }) as HTMLButtonElement;
    expect(start.disabled).toBe(true);

    fireEvent.change(screen.getByPlaceholderText("user/restic"), { target: { value: "user/restic" } });
    fireEvent.change(screen.getByDisplayValue("8000"), { target: { value: "8001" } });
    expect(start.disabled).toBe(false);

    await act(async () => {
      fireEvent.click(start);
    });

    expect(sent).toEqual([{ folder: "user/restic", port: 8001, host: "" }]);
    expect(screen.queryByRole("dialog", { name: en["receiver.server.setUp"] })).toBeNull();
    expect(screen.getByText(server.url)).toBeTruthy();
    expect(screen.getByText(en["receiver.server.protected"])).toBeTruthy();
    expect(screen.getByText(en["receiver.server.templateDownload"])).toBeTruthy();
    expect(screen.getByText("one-time-pw")).toBeTruthy();
    expect(screen.getByText(en["receiver.server.noLogins"])).toBeTruthy();
    openSettings();
    expect(screen.getByText("vault-box")).toBeTruthy();
  });

  it("keeps the login for someone outside the group with the server it belongs to", async () => {
    initial = server;
    await renderWindow();
    openSettings();
    expect(screen.getByText(en["receiver.server.outsideUser"])).toBeTruthy();
    expect(screen.getByText("vault-box")).toBeTruthy();
    expect(screen.queryByRole("dialog", { name: en["receiver.server.setUp"] })).toBeNull();
  });

  it("asks for the address when no check found the server at one, and takes it", async () => {
    initial = { ...server, url: "", needsHost: true };
    await renderWindow();
    expect(screen.getByText(en["receiver.server.needsHost"])).toBeTruthy();
    expect(screen.queryByText(en["receiver.server.noAddress"])).toBeNull();

    const save = screen.getByRole("button", { name: en["settings.save"] }) as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    fireEvent.change(screen.getByLabelText(en["receiver.server.host"]), { target: { value: " 192.168.1.30 " } });
    await act(async () => {
      fireEvent.click(save);
    });
    expect(hosts).toEqual(["192.168.1.30"]);
    expect(screen.getByText("http://192.168.1.30:8001")).toBeTruthy();
    expect(screen.queryByText(en["receiver.server.needsHost"])).toBeNull();
    expect(screen.queryByLabelText(en["receiver.server.host"])).toBeNull();
    openSettings();
    expect((screen.getByLabelText(en["receiver.server.host"]) as HTMLInputElement).value).toBe("192.168.1.30");
  });

  it("offers the Unraid template on the Settings tab", async () => {
    initial = server;
    await renderWindow();
    const got: string[] = [];
    const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
      got.push(this.getAttribute("href") ?? "");
    });
    openSettings();
    fireEvent.click(screen.getByRole("button", { name: en["receiver.server.downloadTemplate"] }));
    click.mockRestore();
    expect(got).toEqual([RECEIVER_TEMPLATE_URL]);
  });

  it("starts with the form and says why when something needs a receiving server", async () => {
    await renderWindow("This needs a receiving server.");
    const form = screen.getByRole("dialog", { name: en["receiver.server.setUp"] });
    expect(form.textContent).toContain("This needs a receiving server.");
    fireEvent.change(screen.getByPlaceholderText("user/restic"), { target: { value: "user/restic" } });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["receiver.server.startContinue"] }));
    });
    expect(sent).toHaveLength(1);
    expect(screen.getByText("one-time-pw")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: en["common.done"] }));
    expect(closed).toEqual([true]);
  });

  it("says on closing that no server runs when the form was left", async () => {
    await renderWindow("This needs a receiving server.");
    fireEvent.click(screen.getByRole("button", { name: en["common.cancel"] }));
    fireEvent.click(screen.getByRole("button", { name: en["common.done"] }));
    expect(closed).toEqual([false]);
  });

  it("does not open the form by itself where a server already runs", async () => {
    initial = server;
    await renderWindow("This needs a receiving server.");
    expect(screen.queryByRole("dialog", { name: en["receiver.server.setUp"] })).toBeNull();
  });

  it("revokes a partner's login on the second press, after saying its copies stay", async () => {
    initial = withPartners;
    await renderWindow();
    expect(screen.getByText("attic")).toBeTruthy();
    expect(screen.getByText("barn")).toBeTruthy();

    await act(async () => {
      fireEvent.click(screen.getAllByRole("button", { name: en["receiver.server.revoke"] })[0]);
    });
    expect(revoked).toEqual([]);
    expect(screen.getByText(en["receiver.server.revokeWarn"].replace("{name}", "attic"))).toBeTruthy();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: new RegExp(en["receiver.server.revokeAsk"]) }));
    });
    expect(revoked).toEqual(["m-attic"]);
    expect(screen.queryByText("attic-login")).toBeNull();
    expect(screen.getByText("barn-login")).toBeTruthy();
  });

  it("stops offering the server on the second press, after saying the logins handed out stay", async () => {
    initial = withPartners;
    await renderWindow();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["receiver.server.forget"] }));
    });
    expect(forgotten).toBe(0);
    expect(screen.getByText(en["receiver.server.forgetWarn"])).toBeTruthy();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: new RegExp(en["receiver.server.forgetAsk"]) }));
    });
    expect(forgotten).toBe(1);
  });

  it("takes the address nodes reach it at and refuses plain http to the internet", async () => {
    initial = server;
    await renderWindow();
    openSettings();
    const field = screen.getByLabelText(en["nodes.address"]);
    fireEvent.change(field, { target: { value: "http://backup.example.org:8000" } });
    expect(screen.getByRole("alert").textContent).toBe(en["nodes.addressPlain"]);
    fireEvent.change(field, { target: { value: "https://backup.example.org" } });
    expect(screen.queryByRole("alert")).toBeNull();
    const save = screen.getAllByRole("button", { name: en["settings.save"] }).find((b) => !(b as HTMLButtonElement).disabled)!;
    await act(async () => {
      fireEvent.click(save);
    });
    expect(nodeAddresses).toEqual(["https://backup.example.org"]);
  });

  it("speaks of nodes and asks no partner address on an instance without a group", async () => {
    grouped = false;
    initial = { ...server, url: "", needsHost: true, logins: [{ memberId: "n1", name: "vps", user: "vps", createdAt: 1_700_000_000 }] };
    await renderWindow();
    expect(screen.queryByText(en["receiver.server.needsHost"])).toBeNull();
    expect(screen.queryByLabelText(en["receiver.server.host"])).toBeNull();
    expect(screen.getByRole("img", { name: `${en["receiver.server.offeredNodes"]} ${en["receiver.server.loginsTipNodes"]}` })).toBeTruthy();
    expect(screen.getByText(en["receiver.server.loginsNodes"])).toBeTruthy();
    expect(screen.queryByText(en["receiver.server.logins"])).toBeNull();
    openSettings();
    expect(screen.queryByLabelText(en["receiver.server.host"])).toBeNull();
    expect(screen.getByLabelText(en["nodes.address"])).toBeTruthy();
    expect(screen.getByText(en["receiver.server.outsideUserNodes"])).toBeTruthy();
    expect(screen.queryByText(en["receiver.server.outsideUser"])).toBeNull();
  });

  it("sets up a server for the nodes on an instance without a group", async () => {
    grouped = false;
    await renderWindow();
    expect(screen.getByText(en["receiver.server.introNodes"])).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: en["receiver.server.setUp"] }));
    const form = screen.getByRole("dialog", { name: en["receiver.server.setUp"] });
    expect(form.textContent).toContain(en["receiver.server.formIntroNodes"]);
    expect(screen.queryByLabelText(en["receiver.server.host"])).toBeNull();
    fireEvent.change(screen.getByPlaceholderText("user/restic"), { target: { value: "user/restic" } });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["receiver.server.start"] }));
    });
    expect(screen.getByRole("img", { name: en["receiver.server.passwordTipNodes"] })).toBeTruthy();
    expect(screen.queryByRole("img", { name: en["receiver.server.passwordTip"] })).toBeNull();
  });
});
