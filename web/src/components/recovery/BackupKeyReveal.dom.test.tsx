// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";

import { setLabelMode } from "../../lib/controls";
import { I18nProvider } from "../../lib/i18n";
import { BackupKeyReveal } from "./BackupKeyReveal";

const KEY = "0123abcd".repeat(8);
const getBackupKey = vi.hoisted(() => vi.fn());
const copyText = vi.hoisted(() => vi.fn());

vi.mock("../../lib/api", async (importOriginal) => ({ ...(await importOriginal<typeof import("../../lib/api")>()), getBackupKey }));
vi.mock("../../lib/clipboard", () => ({ copyText }));

function renderReveal() {
  render(
    <I18nProvider>
      <BackupKeyReveal />
    </I18nProvider>
  );
}

beforeEach(() => {
  localStorage.clear();
  setLabelMode("buttons", "text");
  getBackupKey.mockReset().mockResolvedValue({ ok: true, key: KEY });
  copyText.mockReset().mockResolvedValue(true);
});

afterEach(cleanup);

async function reveal() {
  fireEvent.click(screen.getByRole("button", { name: "Show key" }));
  fireEvent.click(screen.getByRole("button", { name: "Show it now?" }));
  return screen.findByLabelText("Your backup key");
}

it("asks nothing from the server until the second click", () => {
  renderReveal();
  fireEvent.click(screen.getByRole("button", { name: "Show key" }));
  expect(getBackupKey).not.toHaveBeenCalled();
  expect(screen.queryByLabelText("Your backup key")).toBeNull();
});

it("shows the key in eight blocks of eight after the second click", async () => {
  renderReveal();
  const field = (await reveal()) as HTMLInputElement;
  expect(field.value).toBe(Array.from({ length: 8 }, () => "0123abcd").join(" "));
  expect(field.readOnly).toBe(true);
});

it("copies the key without the spaces between the blocks", async () => {
  renderReveal();
  await reveal();
  fireEvent.click(screen.getByRole("button", { name: "Copy" }));
  await waitFor(() => expect(copyText).toHaveBeenCalledWith(KEY));
});

it("hides the key again and asks again before the next showing", async () => {
  renderReveal();
  await reveal();
  fireEvent.click(screen.getByRole("button", { name: "Hide" }));
  expect(screen.queryByLabelText("Your backup key")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Show key" }));
  expect(getBackupKey).toHaveBeenCalledTimes(1);
});

it("says so when the server refuses the key", async () => {
  getBackupKey.mockResolvedValue({ ok: false, error: "sign in first" });
  renderReveal();
  fireEvent.click(screen.getByRole("button", { name: "Show key" }));
  fireEvent.click(screen.getByRole("button", { name: "Show it now?" }));
  expect(await screen.findByRole("alert")).toBeTruthy();
  expect(screen.queryByLabelText("Your backup key")).toBeNull();
});
