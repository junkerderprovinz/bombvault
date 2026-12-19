// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { I18nProvider, en } from "../lib/i18n";

const browse = vi.fn(async (path: string, _hidden?: boolean) => ({
  ok: true,
  dirs: ["appdata", "photos"].map((name) => ({ name, path: path ? `${path}/${name}` : name })),
}));
vi.mock("../lib/api", () => ({
  browse: (p: string, hidden?: boolean) => browse(p, hidden),
  createFolder: vi.fn(),
  getSettings: vi.fn(async () => ({ platform: "generic" })),
  getHealth: vi.fn(async () => ({})),
}));
vi.mock("../lib/toast", () => ({ useToast: () => ({ push: vi.fn() }) }));

import { FolderBrowser } from "./FolderBrowser";

const scrolled: { el: Element; arg: unknown }[] = [];

beforeEach(() => {
  scrolled.length = 0;
  browse.mockClear();
  Element.prototype.scrollIntoView = function (this: Element, arg?: unknown) {
    scrolled.push({ el: this, arg });
  } as Element["scrollIntoView"];
});

afterEach(() => {
  cleanup();
  localStorage.clear();
});

function renderInPlace() {
  render(
    <I18nProvider>
      <FolderBrowser inDialog label="Folder" value="" hostMountRoot="/mnt/user" onChange={() => {}} />
    </I18nProvider>,
  );
}

it("brings the panel in place into view once, when it opens", async () => {
  renderInPlace();
  fireEvent.click(screen.getByRole("button", { name: en["folder.browseTitle"] }));
  await screen.findByRole("button", { name: "photos" });

  const use = screen.getByRole("button", { name: en["folder.use"] });
  expect(scrolled).toHaveLength(1);
  expect(scrolled[0].arg).toEqual({ block: "nearest" });
  expect(scrolled[0].el.contains(use)).toBe(true);
  // The margin is the window body's own bottom padding, so the panel rests
  // with the same room below it as the window's last row.
  expect(scrolled[0].el.className).toContain("scroll-mb-4");

  fireEvent.click(screen.getByRole("button", { name: "photos" }));
  await screen.findByRole("button", { name: ".." });
  expect(scrolled).toHaveLength(1);
});

it("keeps the listing's box while the next folder loads", async () => {
  renderInPlace();
  fireEvent.click(screen.getByRole("button", { name: en["folder.browseTitle"] }));
  const photos = await screen.findByRole("button", { name: "photos" });
  const box = photos.closest("ul")!;

  browse.mockReturnValueOnce(new Promise(() => {}));
  fireEvent.click(photos);
  expect(box.isConnected).toBe(true);
  expect(box.textContent).toContain(en["folder.loading"]);
});

it("opens the folder behind a clicked path segment", async () => {
  renderInPlace();
  fireEvent.click(screen.getByRole("button", { name: en["folder.browseTitle"] }));
  fireEvent.click(await screen.findByRole("button", { name: "photos" }));
  await screen.findByRole("button", { name: ".." });
  fireEvent.click(await screen.findByRole("button", { name: "appdata" }));
  await waitFor(() => expect(browse).toHaveBeenLastCalledWith("photos/appdata", false));

  browse.mockClear();
  const band = screen.getByTitle("/mnt/user/photos/appdata");
  fireEvent.click(within(band).getByRole("button", { name: "photos" }));
  await waitFor(() => expect(browse).toHaveBeenCalledWith("photos", false));
  await waitFor(() => expect(screen.getByTitle("/mnt/user/photos")).toBeTruthy());
});

it("opens the top of the listing from the first path segment", async () => {
  renderInPlace();
  fireEvent.click(screen.getByRole("button", { name: en["folder.browseTitle"] }));
  fireEvent.click(await screen.findByRole("button", { name: "photos" }));
  await screen.findByRole("button", { name: ".." });
  browse.mockClear();
  fireEvent.click(screen.getByRole("button", { name: "/mnt/user" }));
  await waitFor(() => expect(browse).toHaveBeenCalledWith("", false));
});

it("narrows the list to the folders that match the search", async () => {
  renderInPlace();
  fireEvent.click(screen.getByRole("button", { name: en["folder.browseTitle"] }));
  await screen.findByRole("button", { name: "photos" });

  const search = screen.getByRole("searchbox", { name: en["folderPanel.search"] });
  fireEvent.change(search, { target: { value: "APP" } });
  expect(screen.getByRole("button", { name: "appdata" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "photos" })).toBeNull();

  fireEvent.change(search, { target: { value: "zzz" } });
  expect(screen.getByText(en["folderPanel.noMatch"])).toBeTruthy();
});

it("asks for hidden folders once the switch is on", async () => {
  renderInPlace();
  fireEvent.click(screen.getByRole("button", { name: en["folder.browseTitle"] }));
  await screen.findByRole("button", { name: "photos" });
  browse.mockClear();
  fireEvent.click(screen.getByRole("switch", { name: en["folderPanel.hidden"] }));
  await waitFor(() => expect(browse).toHaveBeenCalledWith("", true));
});

it("offers New folder as the last row of the list", async () => {
  renderInPlace();
  fireEvent.click(screen.getByRole("button", { name: en["folder.browseTitle"] }));
  await screen.findByRole("button", { name: "photos" });
  const rows = screen.getAllByRole("listitem");
  expect(rows[rows.length - 1].textContent).toBe(en["folder.newFolder"]);
});

it("opens as a window beside the field when it is not inside a dialog", async () => {
  render(
    <I18nProvider>
      <FolderBrowser label="Folder" value="" hostMountRoot="/mnt/user" onChange={() => {}} />
    </I18nProvider>,
  );
  fireEvent.click(screen.getByRole("button", { name: en["folder.browseTitle"] }));
  const dialog = await screen.findByRole("dialog", { name: "Folder" });
  expect(dialog.className).toContain("glim-pick-window");
  expect(within(dialog).getByRole("button", { name: en["folder.use"] })).toBeTruthy();
});

it("starts with the hidden switch as it was left", async () => {
  localStorage.setItem("bv-picker-hidden", "true");
  renderInPlace();
  fireEvent.click(screen.getByRole("button", { name: en["folder.browseTitle"] }));
  await screen.findByRole("button", { name: "photos" });
  expect(browse).toHaveBeenCalledWith("", true);
});
