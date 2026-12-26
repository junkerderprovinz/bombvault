// @vitest-environment jsdom
// Settings > Security: the card for the sign-in with the address of this instance, and the card for the encryption of
// BombVault's own files and of the backups. The api module is mocked, and the kit's contract answers from a stub of
// fetch.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { componentText } from "@glimstone/core";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { I18nProvider, en } from "../lib/i18n";
import { ToastProvider } from "../lib/toast";
import type { Settings } from "../lib/api";

const saved: string[] = [];
const encryptionSaved: boolean[] = [];
const passwordOpensSaved: boolean[] = [];
const stored = { encryptionEnabled: true, passwordOpensBackups: true, restoreFolder: "" } as Settings;
let refuse = false;
const words = componentText("en");

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    getSettings: () => Promise.resolve({ ok: true, settings: stored, hostMountRoot: "/host/user", platform: "unraid" }),
    getAuth: () => Promise.resolve({ ok: true, enabled: false, authed: false }),
    listContainers: () => Promise.resolve({ ok: true, containers: [] }),
    listVMs: () => Promise.resolve({ ok: true, vms: [] }),
    getStatus: () => Promise.resolve({ ok: true }),
    putSettings: (sent: Settings) => {
      encryptionSaved.push(sent.encryptionEnabled);
      passwordOpensSaved.push(sent.passwordOpensBackups);
      return Promise.resolve({ ok: true });
    },
    getPublicAddress: () => Promise.resolve({ ok: true, address: "" }),
    setPublicAddress: (address: string) => {
      saved.push(address);
      return Promise.resolve(refuse ? { ok: false, code: "address-invalid" } : { ok: true, address });
    },
  };
});

const { SettingsPage } = await import("./Settings");

let visitor: Record<string, unknown> = {};
let settings: Record<string, unknown> = {};
let encryption: Record<string, unknown> | null = null;
let codes: { status: number; body: unknown }[] = [];
let passwordAnswers: { status: number; body: unknown }[] = [];
let passwordsTyped: unknown[] = [];
let settingsSaved: string[] = [];

function answer(url: string, init?: RequestInit): Response {
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
  if (url.endsWith("/api/encryption")) return encryption ? json({ ok: true, ...encryption }) : json({ ok: false }, 500);
  if (url.endsWith("/api/encryption/codes")) {
    const next = codes.shift();
    return json(next?.body, next?.status);
  }
  if (url.endsWith("/api/encryption/password-key")) {
    passwordsTyped.push(JSON.parse(String(init?.body)));
    const next = passwordAnswers.shift();
    return json(next?.body, next?.status);
  }
  if (init?.method === "PATCH") settingsSaved.push(String(init.body));
  return json(kitAnswer(url));
}

// Without a visitor of the test's own the instance is open: everyone is admin, and nothing is set up yet.
function kitAnswer(url: string): unknown {
  const path = new URL(url, "http://bv.test").pathname.replace(/^.*\/api\/signin\/v1\//, "");
  if (path === "me") return { role: "admin", via: "open", owner: false, password: false, twoFactor: false, recoveryLeft: 0, fresh: true, askPassword: true, ...visitor };
  if (path === "settings") return { askPassword: true, ...settings };
  if (path === "options") return { open: true, owner: true, minPassword: 12, signedIn: false, passkeys: false, services: [] };
  if (path === "roles") return { roles: ["admin"], serviceRole: "admin" };
  return { sessions: [], tokens: [], passkeys: [], services: [], accounts: [], presets: [] };
}

beforeEach(() => {
  saved.length = 0;
  encryptionSaved.length = 0;
  passwordOpensSaved.length = 0;
  refuse = false;
  visitor = {};
  settings = {};
  encryption = { offered: true, encrypted: false, readable: true, codes: 0 };
  codes = [];
  passwordAnswers = [];
  passwordsTyped = [];
  settingsSaved = [];
  window.matchMedia = ((query: string) => ({
    matches: true,
    media: query,
    onchange: null,
    addEventListener: () => {},
    removeEventListener: () => {},
    addListener: () => {},
    removeListener: () => {},
    dispatchEvent: () => false,
  })) as unknown as typeof window.matchMedia;
  window.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver;
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => Promise.resolve(answer(String(url), init)));
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function Where() {
  return <output data-testid="where">{useLocation().pathname}</output>;
}

const card = (name: string) => document.querySelector<HTMLElement>(`[data-signin-card="${name}"]`);

async function renderPage() {
  await act(async () => {
    render(
      <MemoryRouter initialEntries={["/settings/security"]}>
        <Routes>
          <Route
            path="/settings/:page"
            element={
              <I18nProvider>
                <ToastProvider>
                  <SettingsPage />
                  <Where />
                </ToastProvider>
              </I18nProvider>
            }
          />
        </Routes>
      </MemoryRouter>,
    );
  });
}

describe("the Security page", () => {
  it("keeps the address once the field is left", async () => {
    await renderPage();
    const field = (await screen.findByLabelText(en["signin.address.label"])) as HTMLInputElement;
    fireEvent.change(field, { target: { value: "https://backup.example" } });
    await act(async () => {
      fireEvent.blur(field);
    });
    expect(saved).toEqual(["https://backup.example"]);
    expect(await screen.findByText(en["signin.address.saved"])).toBeTruthy();
  });

  it("says what is wrong with an address it refuses", async () => {
    refuse = true;
    await renderPage();
    const field = await screen.findByLabelText(en["signin.address.label"]);
    fireEvent.change(field, { target: { value: "backup" } });
    await act(async () => {
      fireEvent.blur(field);
    });
    expect(await screen.findByText(en["signin.address.invalid"])).toBeTruthy();
  });

  it("puts the ways in and the address on one card", async () => {
    await renderPage();
    const field = await screen.findByLabelText(en["signin.address.label"]);
    const signIn = card("signIn")!;
    expect(signIn.contains(field)).toBe(true);
    for (const add of ["signin.tile.password.add", "signin.tile.twoFactor.setupTitle", "signin.tile.passkeys.add"] as const)
      expect(within(signIn).getByRole("button", { name: en[add] }), add).toBeTruthy();
  });

  it("offers no switch for phones, which always pair with the group's words", async () => {
    await renderPage();
    await waitFor(() => expect(card("signIn")).not.toBeNull());
    expect(screen.queryByText(en["apps.phone.title"])).toBeNull();
  });
});

describe("the encryption of BombVault's own files", () => {
  const signedIn = { via: "password", owner: true, password: true };

  it("says that a password is missing", async () => {
    await renderPage();
    expect(await screen.findByText(words.encryptionCard.off)).toBeTruthy();
    expect(screen.getByText(en["ownFiles.offLine"])).toBeTruthy();
  });

  it("asks somebody whose password has not encrypted anything yet to sign in again", async () => {
    visitor = signedIn;
    await renderPage();
    expect(await screen.findByText(en["ownFiles.signInLine"])).toBeTruthy();
  });

  it("shows new recovery codes once and counts them", async () => {
    visitor = signedIn;
    encryption = { offered: true, recoverable: true, encrypted: true, readable: false, codes: 0 };
    codes = [{ status: 200, body: { ok: true, codes: ["aaaa-bbbb", "cccc-dddd"] } }];
    await renderPage();
    const make = await screen.findByRole("button", { name: words.encryptionCard.codesNew });
    expect(screen.getByText(words.encryptionCard.on)).toBeTruthy();
    expect(screen.getByText(en["ownFiles.onLine"])).toBeTruthy();
    encryption = { ...encryption, codes: 2 };
    await act(async () => {
      fireEvent.click(make);
    });
    expect(await screen.findByText("cccc-dddd")).toBeTruthy();
    expect(await screen.findByText(words.encryptionCard.codesLeft.replace("{count}", "2"))).toBeTruthy();
  });

  it("says to sign in again where the question for the password is off", async () => {
    visitor = signedIn;
    encryption = { offered: true, recoverable: true, encrypted: true, readable: false, codes: 0 };
    codes = [{ status: 403, body: { error: "signInAgain", askPassword: false } }];
    await renderPage();
    const make = await screen.findByRole("button", { name: words.encryptionCard.codesNew });
    await act(async () => {
      fireEvent.click(make);
    });
    expect(await screen.findByText(en["signin.errors.confirmOff"])).toBeTruthy();
  });

  it("makes no codes and shows no error when the question for the password is closed", async () => {
    visitor = signedIn;
    encryption = { offered: true, recoverable: true, encrypted: true, readable: false, codes: 0 };
    codes = [{ status: 403, body: { error: "signInAgain", askPassword: true } }];
    await renderPage();
    const make = await screen.findByRole("button", { name: words.encryptionCard.codesNew });
    await act(async () => {
      fireEvent.click(make);
    });
    expect(codes).toEqual([]);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByText(en["signin.errors.confirmOff"])).toBeNull();
  });

  it("names the files that could not be encrypted", async () => {
    visitor = signedIn;
    encryption = { offered: true, recoverable: true, encrypted: false, unconverted: ["signIns", "sshKey"], readable: false, codes: 3 };
    await renderPage();
    expect(await screen.findByText(en["ownFiles.partly"])).toBeTruthy();
    expect(screen.getByText(en["ownFiles.partlyLine"].replace("{files}", "cloud sign-ins and SSH key"))).toBeTruthy();
    expect(screen.queryByText(words.encryptionCard.on)).toBeNull();
    expect(screen.getByRole("button", { name: words.encryptionCard.codesAgain })).toBeTruthy();
  });

  it("names the files that stayed encrypted after the password was removed", async () => {
    encryption = { offered: true, recoverable: false, encrypted: false, unconverted: ["settings"], readable: true, codes: 0 };
    await renderPage();
    expect(await screen.findByText(en["ownFiles.partlyBack"])).toBeTruthy();
    expect(screen.getByText(en["ownFiles.partlyLine"].replace("{files}", en["ownFiles.settings"]))).toBeTruthy();
  });

  it("waits with its answer until the files are converted", async () => {
    visitor = signedIn;
    encryption = { offered: true, recoverable: true, encrypted: false, unconverted: [], changing: true, readable: false, codes: 0 };
    await renderPage();
    expect(card("encryption")).toBeNull();
    encryption = { ...encryption, encrypted: true, changing: false };
    expect(await screen.findByText(words.encryptionCard.on, undefined, { timeout: 10_000 })).toBeTruthy();
  }, 15_000);

  it("stays out where the system keeps the key", async () => {
    encryption = { offered: false };
    await renderPage();
    await waitFor(() => expect(card("signIn")).not.toBeNull());
    expect(card("encryption")).toBeNull();
    expect(screen.queryByText(words.encryptionCard.off)).toBeNull();
  });
});

describe("the encryption of the backups", () => {
  const cases: [string, Record<string, unknown> | null][] = [
    ["under the band for BombVault's own files", { offered: true, recoverable: true, encrypted: true, readable: false, codes: 5 }],
    ["where the system keeps the key", { offered: false }],
    ["while files are being converted", { offered: true, recoverable: true, changing: true }],
    ["when the server cannot say how it keeps its own files", null],
  ];

  it.each(cases)("shows the picture, the switch and the recovery kit, %s", async (_, state) => {
    encryption = state;
    await renderPage();
    const picture = await screen.findByRole("img", { name: en["tile.crypt.sceneAlt"] });
    const box = picture.closest<HTMLElement>(".glim-notch-card")!;
    expect(within(box).getByText(words.encryptionCard.title)).toBeTruthy();
    expect(within(box).getByRole("switch", { name: en["tile.crypt.toggle"] })).toBeTruthy();
    expect(within(box).getByText(en["recovery.title"])).toBeTruthy();
  });

  it("stands right under the sign-in", async () => {
    encryption = { offered: true, recoverable: true, encrypted: true, readable: false, codes: 5 };
    visitor = { via: "password", owner: true, password: true };
    await renderPage();
    await screen.findByText(words.encryptionCard.title);
    const cards = [...document.querySelectorAll("[data-signin-card]")].map((c) => c.getAttribute("data-signin-card"));
    expect(cards.slice(0, 2)).toEqual(["signIn", "encryption"]);
  });

  it("turns the encryption of new backups off", async () => {
    await renderPage();
    const toggle = await screen.findByRole("switch", { name: en["tile.crypt.toggle"] });
    await act(async () => {
      fireEvent.click(toggle);
    });
    expect(encryptionSaved).toEqual([false]);
    expect(await screen.findByRole("img", { name: en["tile.crypt.sceneAltOpen"] })).toBeTruthy();
    expect(document.querySelector('.glim-confirm [role="switch"]')?.getAttribute("aria-label")).toBe(en["tile.crypt.toggle"]);
  });

  it("opens the page with the recovery kit", async () => {
    await renderPage();
    const row = (await screen.findByText(en["recovery.title"])).closest<HTMLElement>('[data-glim="FieldRow"]')!;
    await act(async () => {
      fireEvent.click(within(row).getByRole("button", { name: en["instances.open"] }));
    });
    expect(screen.getByTestId("where").textContent).toBe("/settings/restore");
  });
});

describe("the password that opens the backups", () => {
  const signedIn = { via: "password", owner: true, password: true };
  const own = { offered: true, recoverable: true, encrypted: true, readable: false, codes: 5 };
  const places = (...list: [string, string][]) => list.map(([location, state]) => ({ location, state }));
  const passwordKey = (change: Record<string, unknown>) => ({ on: true, busy: false, tooShort: false, places: [], ...change });
  const line = (key: "adding" | "waiting" | "waitingSignIn" | "older" | "removal", names: string) => en[`passwordKey.${key}`].replace("{places}", names);

  it("says that it opens every storage location", async () => {
    visitor = signedIn;
    encryption = { ...own, passwordKey: passwordKey({ places: places(["Bottich", "held"], ["Cloud", "held"]) }) };
    await renderPage();
    expect(await screen.findByText(en["passwordKey.all"])).toBeTruthy();
    expect(screen.queryByRole("button", { name: en["passwordKey.add"] })).toBeNull();
  });

  it("takes the password for the places that wait for it", async () => {
    visitor = signedIn;
    encryption = { ...own, passwordKey: passwordKey({ places: places(["Bottich", "held"], ["Cloud", "waiting"], ["Attic", "waiting"]) }) };
    const done = passwordKey({ places: places(["Bottich", "held"], ["Cloud", "held"], ["Attic", "held"]) });
    passwordAnswers = [
      { status: 401, body: { error: "wrongPassword" } },
      { status: 200, body: { ok: true, passwordKey: done } },
    ];
    await renderPage();
    expect(await screen.findByText(line("waiting", "Cloud and Attic"))).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: en["passwordKey.add"] }));
    const type = async (password: string) => {
      fireEvent.change(screen.getByLabelText(words.encryptionCard.current), { target: { value: password } });
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: en["passwordKey.add"] }));
      });
    };
    await type("a wrong guess");
    expect(await screen.findByText(words.encryptionCard.wrong)).toBeTruthy();
    encryption = { ...encryption, passwordKey: done };
    await type("kaiserschmarrn mit mus");
    expect(await screen.findByText(en["passwordKey.all"])).toBeTruthy();
    expect(passwordsTyped).toEqual([{ password: "a wrong guess" }, { password: "kaiserschmarrn mit mus" }]);
    expect(screen.queryByLabelText(words.encryptionCard.current)).toBeNull();
  });

  it("says when a place still did not take the password", async () => {
    visitor = signedIn;
    const waiting = passwordKey({ places: places(["Cloud", "waiting"]) });
    encryption = { ...own, passwordKey: waiting };
    passwordAnswers = [{ status: 200, body: { ok: true, passwordKey: waiting } }];
    await renderPage();
    fireEvent.click(await screen.findByRole("button", { name: en["passwordKey.add"] }));
    fireEvent.change(screen.getByLabelText(words.encryptionCard.current), { target: { value: "kaiserschmarrn mit mus" } });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["passwordKey.add"] }));
    });
    expect(await screen.findByText(en["passwordKey.unreached"])).toBeTruthy();
    expect(screen.getByText(line("waiting", "Cloud"))).toBeTruthy();
  });

  it("asks an account with two-factor to sign in again instead", async () => {
    visitor = { ...signedIn, twoFactor: true };
    encryption = { ...own, passwordKey: passwordKey({ places: places(["Cloud", "waiting"]) }) };
    await renderPage();
    expect(await screen.findByText(line("waitingSignIn", "Cloud"))).toBeTruthy();
    expect(screen.queryByRole("button", { name: en["passwordKey.add"] })).toBeNull();
  });

  it("names the places an older password still opens and those that kept a key", async () => {
    visitor = signedIn;
    encryption = { ...own, passwordKey: passwordKey({ on: false, places: places(["Vault", "older"], ["Cloud", "removal"]) }) };
    await renderPage();
    expect(await screen.findByText(line("older", "Vault"))).toBeTruthy();
    expect(screen.getByText(line("removal", "Cloud"))).toBeTruthy();
    expect(screen.queryByText(en["passwordKey.all"])).toBeNull();
  });

  it("says what is missing without a password and with a short one", async () => {
    encryption = { ...own, passwordKey: passwordKey({}) };
    await renderPage();
    expect(await screen.findByText(en["passwordKey.noPassword"])).toBeTruthy();
    cleanup();
    visitor = signedIn;
    encryption = { ...own, passwordKey: passwordKey({ tooShort: true }) };
    await renderPage();
    expect(await screen.findByText(en["passwordKey.short"])).toBeTruthy();
  });

  it("says which places are getting the password while their keys are being added", async () => {
    visitor = signedIn;
    encryption = { ...own, passwordKey: passwordKey({ busy: true, places: places(["Cloud", "waiting"]) }) };
    await renderPage();
    expect(await screen.findByText(line("adding", "Cloud"))).toBeTruthy();
    expect(screen.queryByText(line("waiting", "Cloud"))).toBeNull();
    encryption = { ...encryption, passwordKey: passwordKey({ places: places(["Cloud", "held"]) }) };
    expect(await screen.findByText(en["passwordKey.all"], undefined, { timeout: 10_000 })).toBeTruthy();
  }, 15_000);

  it("is switched off with one click", async () => {
    visitor = signedIn;
    encryption = { ...own, passwordKey: passwordKey({ places: places(["Cloud", "held"]) }) };
    await renderPage();
    const toggle = await screen.findByRole("switch", { name: en["passwordKey.title"] });
    encryption = { ...encryption, passwordKey: passwordKey({ on: false }) };
    await act(async () => {
      fireEvent.click(toggle);
    });
    expect(passwordOpensSaved).toEqual([false]);
    await waitFor(() => expect(screen.queryByText(en["passwordKey.all"])).toBeNull());
  });

  it("stays out where the instance has no login of its own", async () => {
    encryption = own;
    await renderPage();
    expect(await screen.findByRole("switch", { name: en["tile.crypt.toggle"] })).toBeTruthy();
    expect(screen.queryByRole("switch", { name: en["passwordKey.title"] })).toBeNull();
  });
});

describe("the switch for the sign-in", () => {
  it("turns the sign-in off", async () => {
    visitor = { via: "password", owner: true, password: true };
    settings = { signIn: true };
    await renderPage();
    const toggle = await screen.findByRole("switch", { name: words.signInSwitch.label });
    await act(async () => {
      fireEvent.click(toggle);
    });
    expect(settingsSaved).toEqual([JSON.stringify({ signIn: false })]);
  });

  it("leaves the password open to change while the sign-in is off, and new codes ask for it", async () => {
    visitor = { via: "noSignIn", owner: true, password: true };
    settings = { signIn: false };
    encryption = { offered: true, recoverable: true, encrypted: true, readable: false, codes: 0 };
    await renderPage();
    expect(await screen.findByRole("switch", { name: words.signInSwitch.label })).toBeTruthy();
    expect((screen.getByRole("button", { name: en["signin.tile.password.change"] }) as HTMLButtonElement).disabled).toBe(false);
    codes = [
      { status: 401, body: { error: "wrongPassword" } },
      { status: 200, body: { ok: true, codes: ["aaaa-bbbb"] } },
    ];
    fireEvent.click(await screen.findByRole("button", { name: words.encryptionCard.codesNew }));
    const type = async (password: string) => {
      fireEvent.change(screen.getByLabelText(words.encryptionCard.current), { target: { value: password } });
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: words.encryptionCard.codesNew }));
      });
    };
    await type("a wrong guess");
    expect(await screen.findByText(words.encryptionCard.wrong)).toBeTruthy();
    await type("kaiserschmarrn");
    expect(await screen.findByText("aaaa-bbbb")).toBeTruthy();
  });
});
