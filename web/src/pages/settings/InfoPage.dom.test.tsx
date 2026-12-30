// @vitest-environment jsdom
// The Info page: BombVault's version with the check for a newer release, the
// versions of what it brings along, the ways to get help and the list of what
// the last update changed. The check runs on the server and can be refused,
// and the bug report can be too; both refusals have to reach the person in words.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, waitFor, within } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router-dom";
import { componentText } from "@glimstone/core";
import { I18nProvider, en } from "../../lib/i18n";
import { GLIMSTONE_VERSION } from "../../lib/glimstoneVersion";
import { IconSync } from "../../components/navGlyphs";

const api = vi.hoisted(() => ({
  getVersions: vi.fn(),
  checkForUpdate: vi.fn(),
  downloadDiagnostics: vi.fn(),
}));
const pushed: { message: string; severity?: string }[] = [];

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  ...api,
}));

const platform = vi.hoisted(() => ({ desktop: false }));
vi.mock("../../lib/usePlatform", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/usePlatform")>()),
  useDesktopApp: () => platform.desktop,
}));

vi.mock("../../lib/toast", () => ({
  useToast: () => ({
    push: (message: string, severity?: string) => pushed.push({ message, severity }),
    quiet: false,
    setQuiet: () => {},
  }),
}));

const { InfoPage } = await import("./pages/InfoPage");

async function renderPage() {
  await act(async () => {
    render(
      <I18nProvider>
        <MemoryRouter>
          <InfoPage />
        </MemoryRouter>
      </I18nProvider>
    );
  });
}

function card(title: string): HTMLElement {
  const el = document.querySelector<HTMLElement>(`[data-search-card="${title}"]`);
  if (!el) throw new Error(`no card ${title}`);
  return el;
}

const words = componentText("en");
const version = () => within(card(en["about.version"]));
const components = () => within(card(en["tile.info.components"]));
const checkButton = () => version().getByRole("button", { name: words.versionCard.check });
const state = () => version().getByRole("status").textContent ?? "";

async function check() {
  await act(async () => {
    fireEvent.click(checkButton());
  });
}

beforeEach(() => {
  localStorage.setItem("bv-lang", "en");
  api.getVersions.mockResolvedValue({ ok: true, versions: { bombvault: "10.0.0", restic: "0.18.1", rclone: null } });
});

afterEach(() => {
  cleanup();
  platform.desktop = false;
  vi.restoreAllMocks();
  for (const fn of Object.values(api)) fn.mockReset();
  pushed.length = 0;
  localStorage.removeItem("bv-lang");
  localStorage.removeItem("bombvault.lastUpdateCheck");
});

describe("the Version card", () => {
  it("holds BombVault alone, with a number that opens its newest release", async () => {
    await renderPage();
    const link = version().getByRole("link", { name: "10.0.0" });
    expect(link.getAttribute("href")).toBe("https://github.com/junkerderprovinz/bombvault/releases/latest");
    expect(version().getByText("BombVault")).toBeTruthy();
    for (const name of ["GlimStone", "restic", "rclone"]) expect(card(en["about.version"]).textContent).not.toContain(name);
  });

  it("shows a tagged version without its v", async () => {
    api.getVersions.mockResolvedValue({ ok: true, versions: { bombvault: "v10.0.0", restic: "0.18.1", rclone: "v1.75.2" } });
    await renderPage();
    expect(version().getByRole("link", { name: "10.0.0" })).toBeTruthy();
    expect(card(en["about.version"]).textContent).not.toMatch(/\bv\d/);
  });

  it("names GlimStone 5.4.10, the release its cards follow", () => {
    expect(GLIMSTONE_VERSION).toBe("5.4.10");
  });

  it("asks the server only when Check for updates is pressed, and says it has not looked before", async () => {
    await renderPage();
    expect(api.checkForUpdate).not.toHaveBeenCalled();
    expect(state()).toBe(words.versionCard.unchecked);
    expect(state()).not.toContain(words.versionCard.current);
  });

  it("wears the two arrows on Check for updates", async () => {
    await renderPage();
    const drawn = checkButton().querySelector("svg")?.innerHTML;
    const { container } = render(<IconSync />);
    expect(drawn).toBe(container.querySelector("svg")?.innerHTML);
  });

  it("says it is up to date and when it checked, once nothing newer exists", async () => {
    api.checkForUpdate.mockResolvedValue({
      ok: true,
      update: { current: "10.0.0", latest: "10.0.0", updateAvailable: false, releaseUrl: "" },
    });
    await renderPage();
    await check();
    expect(state()).toContain(words.versionCard.current);
    expect(version().getByRole("status").querySelector(".glim-version-note")?.textContent).toBeTruthy();
    expect(checkButton()).toBeTruthy();
  });

  it("names a newer version, leads to the update guide and opens its notes in a window from What's new", async () => {
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    api.checkForUpdate.mockResolvedValue({
      ok: true,
      update: { current: "10.0.0", latest: "v10.0.1", updateAvailable: true, releaseUrl: "https://example.org/v10.0.1" },
    });
    await renderPage();
    await check();
    expect(state()).toContain(words.versionCard.available("10.0.1"));
    expect(version().queryByRole("button", { name: words.versionCard.check })).toBeNull();
    expect(version().queryByRole("link", { name: /10\.0\.1/ })).toBeNull();
    fireEvent.click(version().getByRole("button", { name: words.versionCard.guide }));
    expect(open).toHaveBeenLastCalledWith(
      "https://junkerderprovinz.github.io/bombvault/getting-started/#update",
      "_blank",
      "noopener,noreferrer",
    );
    const fetched = vi.spyOn(globalThis, "fetch").mockResolvedValue(new Response(JSON.stringify({ ok: true, body: "## Added\n\n- Faster" }), { status: 200 }));
    await act(async () => {
      fireEvent.click(version().getByRole("button", { name: words.versionCard.whatsNew }));
    });
    const notes = document.querySelector<HTMLElement>('[role="dialog"]')!;
    expect(notes.textContent).toContain(en["whatsNew.windowTitle"].replace("{version}", "10.0.1"));
    expect(fetched.mock.calls.at(-1)?.[0]).toContain("/api/release-notes?version=v10.0.1");
    expect(within(notes).getByRole("link", { name: en["whatsnew.viewOnGitHub"] }).getAttribute("href")).toBe(
      "https://github.com/junkerderprovinz/bombvault/releases/tag/v10.0.1",
    );
  });

  it.each([
    ["dev-build", "tile.info.refused.devBuild"],
    ["offline", "tile.info.refused.offline"],
    ["rate-limited", "tile.info.refused.rateLimited"],
    ["bad-response", "tile.info.refused.badResponse"],
  ] as const)("says the check failed and why when it is refused as %s", async (code, key) => {
    api.checkForUpdate.mockResolvedValue({ ok: false, code });
    await renderPage();
    await check();
    expect(state()).toContain(words.versionCard.failed);
    expect(state()).toContain(en[key]);
    expect(version().getByRole("status").getAttribute("data-tone")).toBe("fail");
  });

  it("says so as well when the request itself fails", async () => {
    api.checkForUpdate.mockRejectedValue(new Error("HTTP 502 Bad Gateway"));
    await renderPage();
    await check();
    expect(state()).toContain("HTTP 502 Bad Gateway");
  });

  it("remembers the last answer for the version that asked, and forgets it after an update", async () => {
    api.checkForUpdate.mockResolvedValue({
      ok: true,
      update: { current: "10.0.0", latest: "v10.0.1", updateAvailable: true, releaseUrl: "https://example.org/v10.0.1" },
    });
    await renderPage();
    await check();
    cleanup();

    await renderPage();
    expect(api.checkForUpdate).toHaveBeenCalledTimes(1);
    expect(state()).toContain(words.versionCard.available("10.0.1"));
    cleanup();

    api.getVersions.mockResolvedValue({ ok: true, versions: { bombvault: "10.0.1", restic: "0.18.1", rclone: null } });
    await renderPage();
    expect(state()).toBe(words.versionCard.unchecked);
  });
});

describe("the switch for automatic updates", () => {
  const autoSwitch = () => version().getByRole("switch", { name: words.versionCard.auto });

  it("stands refused in a container, which cannot replace itself, and says why", async () => {
    await renderPage();
    expect(autoSwitch().getAttribute("aria-disabled")).toBe("true");
    expect(autoSwitch().getAttribute("aria-checked")).toBe("false");
    expect(version().getByText(en["tile.info.autoRefusedContainer"])).toBeTruthy();
  });

  it("stands refused in the desktop app as well, with the desktop app's reason", async () => {
    platform.desktop = true;
    await renderPage();
    expect(autoSwitch().getAttribute("aria-disabled")).toBe("true");
    expect(version().getByText(en["tile.info.autoRefusedDesktop"])).toBeTruthy();
    expect(version().queryByText(en["tile.info.autoRefusedContainer"])).toBeNull();
  });

  it("explains what the switch would do in the (i) beside it", async () => {
    await renderPage();
    expect(version().getByLabelText(words.versionCard.autoHint.replace("{app}", "BombVault"))).toBeTruthy();
  });

  it("leaves the stored setting alone when it is pressed", async () => {
    await renderPage();
    fireEvent.click(autoSwitch());
    expect(autoSwitch().getAttribute("aria-checked")).toBe("false");
  });

  it("leads the desktop app to the newest release rather than the container guide", async () => {
    platform.desktop = true;
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    api.checkForUpdate.mockResolvedValue({
      ok: true,
      update: { current: "10.0.0", latest: "v10.0.1", updateAvailable: true, releaseUrl: "https://example.org/v10.0.1" },
    });
    await renderPage();
    await check();
    fireEvent.click(version().getByRole("button", { name: words.versionCard.guide }));
    expect(open).toHaveBeenLastCalledWith("https://github.com/junkerderprovinz/bombvault/releases/latest", "_blank", "noopener,noreferrer");
  });
});

// GlimStone closes every hint of the card as a sentence.
const sentence = (tip: string) => (/\p{P}$/u.test(tip) ? tip : `${tip}.`);

describe("the Components card", () => {
  it("lists the bundled tools by name and GlimStone last, each with what it is in its (i)", async () => {
    await renderPage();
    const names = [...card(en["tile.info.components"]).querySelectorAll(".glim-version-part")].map((el) => el.textContent);
    expect(names).toEqual(["rclone", "restic", "GlimStone"]);
    for (const tip of [en["tile.info.resticHint"], en["tile.info.rcloneHint"], words.componentsCard.design]) {
      expect(components().getByLabelText(sentence(tip))).toBeTruthy();
    }
  });

  it("opens each project's newest release from its number, and says so where a version is unknown", async () => {
    await renderPage();
    expect(components().getByRole("link", { name: "0.18.1" }).getAttribute("href")).toBe("https://github.com/restic/restic/releases/latest");
    expect(components().getByRole("link", { name: "5.4.10" }).getAttribute("href")).toBe(
      "https://github.com/junkerderprovinz/glimstone/releases/latest",
    );
    expect(components().getByText(en["tile.info.versionUnknown"])).toBeTruthy();
  });

  it("lists the libraries the server links among the tools, each with what it does in its (i)", async () => {
    const lib = (name: string, version: string, repoUrl: string) => ({ name, version, build: version, repoUrl, hint: {} });
    api.getVersions.mockResolvedValue({
      ok: true,
      versions: {
        bombvault: "10.0.0",
        restic: "0.18.1",
        rclone: "1.71.1",
        libraries: [
          lib("Yggdrasil", "v0.5.15", "https://github.com/yggdrasil-network/yggdrasil-go"),
          lib("age", "v1.4.0", "https://github.com/FiloSottile/age"),
          lib("ParleyPort", "v1.6.7", "https://github.com/junkerderprovinz/parleyport"),
          lib("Adiantum", "v1.1.1", "https://github.com/lukechampine/adiantum"),
        ],
      },
    });
    await renderPage();
    const names = [...card(en["tile.info.components"]).querySelectorAll(".glim-version-part")].map((el) => el.textContent);
    expect(names).toEqual(["Adiantum", "age", "rclone", "restic", "Yggdrasil", "ParleyPort", "GlimStone"]);
    for (const tip of [en["tile.info.yggdrasilHint"], en["tile.info.ageHint"], en["tile.info.parleyportHint"], en["tile.info.adiantumHint"]]) {
      expect(components().getByLabelText(sentence(tip))).toBeTruthy();
    }
    expect(components().getByRole("link", { name: "1.4.0" }).getAttribute("href")).toBe("https://github.com/FiloSottile/age/releases/latest");
    expect(components().getByRole("link", { name: "1.1.1" }).getAttribute("href")).toBe("https://github.com/lukechampine/adiantum/tags");
  });

  it("lists PommelPorter where the desktop app comes in its installer", async () => {
    api.getVersions.mockResolvedValue({
      ok: true,
      versions: { bombvault: "10.0.0", restic: "0.18.1", rclone: "1.71.1", installer: "v1.3.5" },
    });
    await renderPage();
    const names = [...card(en["tile.info.components"]).querySelectorAll(".glim-version-part")].map((el) => el.textContent);
    expect(names).toEqual(["rclone", "restic", "PommelPorter", "GlimStone"]);
    expect(components().getByLabelText(sentence(words.componentsCard.installer))).toBeTruthy();
    expect(components().getByRole("link", { name: "1.3.5" }).getAttribute("href")).toBe(
      "https://github.com/junkerderprovinz/pommelporter/releases/latest",
    );
  });

  it("lists WinFsp after PommelPorter where the installer brings it along", async () => {
    api.getVersions.mockResolvedValue({
      ok: true,
      versions: { bombvault: "10.0.0", restic: "0.18.1", rclone: "1.71.1", installer: "v1.3.5", winfsp: "2.2" },
    });
    await renderPage();
    const names = [...card(en["tile.info.components"]).querySelectorAll(".glim-version-part")].map((el) => el.textContent);
    expect(names).toEqual(["rclone", "restic", "PommelPorter", "WinFsp", "GlimStone"]);
    expect(components().getByLabelText(sentence(en["tile.info.winfspHint"]))).toBeTruthy();
    expect(components().getByRole("link", { name: "2.2" }).getAttribute("href")).toBe("https://github.com/winfsp/winfsp/releases/latest");
  });

  it("shows no licence anywhere on the card", async () => {
    await renderPage();
    const text = card(en["tile.info.components"]).textContent ?? "";
    for (const name of ["BSD-2-Clause", "MIT", "AGPL-3.0"]) expect(text).not.toContain(name);
    expect(card(en["tile.info.components"]).querySelector(".glim-version-license")).toBeNull();
  });
});

describe("the Help card", () => {
  const help = () => within(card(en["tile.info.help"]));

  it("opens the welcome page again, for an install that is long past it", async () => {
    function Where() {
      const at = useLocation();
      return <output data-testid="where">{at.pathname + at.search}</output>;
    }
    await act(async () => {
      render(
        <I18nProvider>
          <MemoryRouter>
            <InfoPage />
            <Where />
          </MemoryRouter>
        </I18nProvider>
      );
    });
    const row = help().getByText(en["tile.info.welcome"]).closest("[data-search-row], div")!.parentElement!;
    fireEvent.click(within(row).getByRole("button", { name: en["instances.open"] }));
    expect(document.querySelector('[data-testid="where"]')?.textContent).toBe("/welcome?again");
  });

  it("offers GitHub, Discord, the manual and the bug report, in that order, and no mail", async () => {
    await renderPage();
    const names = help()
      .getAllByRole("button")
      .map((b) => b.getAttribute("aria-label") ?? b.textContent ?? "");
    const at = (word: string) => names.findIndex((n) => n.includes(word));
    const order = [en["about.repo"], en["about.discord"], en["tile.info.manual"], en["tile.info.bugReport"]].map(at);
    expect(order.every((i) => i >= 0)).toBe(true);
    expect([...order].sort((a, b) => a - b)).toEqual(order);
    expect(names.some((n) => /e-?mail/i.test(n))).toBe(false);
    expect(help().getByText(en["about.report"]).textContent).not.toMatch(/e-?mail/i);
  });

  it("names Discord in its sentence and opens the server's invite in the browser", async () => {
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    await renderPage();
    expect(help().getByText(en["about.report"]).textContent).toMatch(/Discord/);
    const discord = help().getByRole("button", { name: new RegExp(en["about.discord"]) });
    expect(discord.closest(".glim-readme-btn-unit")?.className).toContain("glim-tile-discord");
    expect(discord.querySelector(".glim-discord-mark svg")).not.toBeNull();
    fireEvent.click(discord);
    expect(open).toHaveBeenCalledWith("https://discord.gg/RSdmzWtN25", "_blank", "noopener,noreferrer");
  });

  it("opens the documentation in the browser from the manual button, which says Open", async () => {
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    await renderPage();
    const manual = help().getByRole("button", { name: new RegExp(en["tile.info.manual"]) });
    expect(manual.textContent).toContain(en["instances.open"]);
    fireEvent.click(manual);
    expect(open).toHaveBeenCalledWith("https://junkerderprovinz.github.io/bombvault/", "_blank", "noopener,noreferrer");
  });

  it("draws the manual's book closed at rest and brings the open one for the pointer, a finger and the focus", async () => {
    await renderPage();
    const manual = help().getByRole("button", { name: new RegExp(en["tile.info.manual"]) });
    const drawings = [...manual.querySelectorAll(".glim-docs-mark svg")];
    expect(drawings.map((svg) => svg.getAttribute("class"))).toEqual(["glim-mark-rest", "glim-mark-hover"]);
    // Each drawing in the square cropped to its own ink, like the envelope's two.
    expect(drawings.map((svg) => svg.getAttribute("viewBox"))).toEqual(["0 0 14 14", "0 0.125 14 14"]);
  });

  it("puts the bug of the glyph set on the bug report", async () => {
    await renderPage();
    const report = help().getByRole("button", { name: new RegExp(en["tile.info.bugReport"]) });
    // The bug has a line drawing, so it stands on the line set's grid and moves
    // its filled drawing, cropped to its ink, onto it.
    const svg = report.querySelector(".glim-github-mark svg");
    expect(svg?.getAttribute("viewBox")).toBe("0 0 24 24");
    expect(svg?.querySelector(".glim-glyph-filled")?.getAttribute("transform")).toBe("matrix(1.72662 0 0 1.72662 -0.0863309 -0.0863309)");
  });

  it("downloads the bug report when its button is pressed", async () => {
    api.downloadDiagnostics.mockResolvedValue(null);
    await renderPage();
    fireEvent.click(help().getByRole("button", { name: new RegExp(en["tile.info.bugReport"]) }));
    await waitFor(() => expect(api.downloadDiagnostics).toHaveBeenCalledTimes(1));
    expect(pushed).toHaveLength(0);
  });

  it("shows the server's refusal of the bug report in its own words", async () => {
    api.downloadDiagnostics.mockResolvedValue("set a login password before downloading the diagnostics bundle");
    await renderPage();
    fireEvent.click(help().getByRole("button", { name: new RegExp(en["tile.info.bugReport"]) }));
    await waitFor(() => expect(pushed).toHaveLength(1));
    expect(pushed[0].message).toContain("login password");
    expect(pushed[0].severity).toBe("fail");
  });
});

describe("the list of what is new", () => {
  it("is a button of the Version card, and Components, Help and About follow in that order", async () => {
    await renderPage();
    const titles = [...document.querySelectorAll("[data-search-card]")].map((el) => el.getAttribute("data-search-card"));
    expect(titles).toEqual([en["about.version"], en["tile.info.components"], en["tile.info.help"], en["about.title"]]);
    expect(version().getByRole("button", { name: words.versionCard.whatsNew })).toBeTruthy();
  });

  it("has one button for the window, before the update check", async () => {
    await renderPage();
    const names = version()
      .getAllByRole("button")
      .map((button) => button.textContent ?? "");
    const at = (label: string) => names.findIndex((name) => name.includes(label));
    expect(at(en["whatsNew.notesTab"])).toBe(-1);
    expect(at(words.versionCard.whatsNew)).toBeGreaterThanOrEqual(0);
    expect(at(words.versionCard.check)).toBe(at(words.versionCard.whatsNew) + 1);
  });
});

describe("the About card", () => {
  it("is called About alone, without the app's name", async () => {
    await renderPage();
    expect(en["about.title"]).toBe("About");
    expect(card(en["about.title"])).toBeTruthy();
  });

  it("holds what BombVault is and the ways to give, and leaves reporting to Help", async () => {
    await renderPage();
    const about = within(card(en["about.title"]));
    expect(about.getByText(en["about.body"])).toBeTruthy();
    expect(about.getByRole("button", { name: new RegExp(en["about.paypal"]) })).toBeTruthy();
    expect(about.queryByRole("button", { name: new RegExp(en["about.repo"]) })).toBeNull();
  });
});
