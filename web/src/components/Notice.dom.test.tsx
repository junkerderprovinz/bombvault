// @vitest-environment jsdom
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { componentText, restoreNotices, setStoragePrefix } from "@glimstone/core";

// main.tsx sets it at boot, before anything reads a stored choice.
setStoragePrefix("bv");

const DISMISS = componentText("en").notice.dismiss;
const notices = () => Array.from(document.querySelectorAll<HTMLElement>('[data-glim="Notice"]'));

type NoticeComponent = typeof import("./Notice").Notice;

// A reload starts the modules afresh, so all a dismissal leaves behind is what
// the browser stored.
async function load(): Promise<(node: (Notice: NoticeComponent) => ReactNode) => void> {
  cleanup();
  vi.resetModules();
  const [{ I18nProvider }, { Notice }] = await Promise.all([import("../lib/i18n"), import("./Notice")]);
  return (node) => {
    render(<I18nProvider>{node(Notice)}</I18nProvider>);
  };
}

function dismiss(text: string) {
  const notice = notices().find((n) => n.textContent?.includes(text));
  act(() => {
    fireEvent.click(within(notice!).getByRole("button", { name: DISMISS }));
  });
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  // GlimStone keeps what storage refused in the page, which outlives a test.
  restoreNotices();
  localStorage.clear();
});

it("is GlimStone's notice on the soft warn wash, with its text, its action and the cross that dismisses it", async () => {
  const show = await load();
  show((Notice) => (
    <Notice dismissKey="test" action={<button type="button">Set a password</button>}>
      Open to everyone
    </Notice>
  ));
  const [box] = notices();
  expect(box!.className).toBe("glim-notice glim-notice--warn");
  const notice = within(box!);
  expect(notice.getByText("Open to everyone").className).toBe("glim-notice-text");
  expect(notice.getByRole("button", { name: "Set a password" }).parentElement!.className).toBe("glim-notice-action");
  expect(notice.getByRole("button", { name: DISMISS }).className).toContain("glim-notice-dismiss");
});

it("goes away when dismissed and stays away after a reload", async () => {
  let show = await load();
  show((Notice) => <Notice dismissKey="test">Open to everyone</Notice>);
  dismiss("Open to everyone");
  expect(screen.queryByText("Open to everyone")).toBeNull();

  show = await load();
  show((Notice) => <Notice dismissKey="test">Open to everyone</Notice>);
  expect(screen.queryByText("Open to everyone")).toBeNull();
});

it("dismisses only the notice whose cross was pressed", async () => {
  const show = await load();
  show((Notice) => (
    <>
      <Notice dismissKey="api">Tokens are open</Notice>
      <Notice dismissKey="mcp">Keys are open</Notice>
    </>
  ));
  dismiss("Tokens are open");
  expect(screen.queryByText("Tokens are open")).toBeNull();
  expect(screen.getByText("Keys are open")).toBeTruthy();
});

it("shows where the browser refuses storage and goes away for now without storing anything", async () => {
  // Only the notices' entries: the language setting reads storage as well.
  const read = Storage.prototype.getItem;
  const write = Storage.prototype.setItem;
  const refuse = (key: string) => {
    if (key.startsWith("bv-notice-")) throw new DOMException("refused", "SecurityError");
  };
  vi.spyOn(Storage.prototype, "getItem").mockImplementation(function (this: Storage, key: string) {
    refuse(key);
    return read.call(this, key);
  });
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(function (this: Storage, key: string, value: string) {
    refuse(key);
    write.call(this, key, value);
  });

  const show = await load();
  show((Notice) => <Notice dismissKey="test">Open to everyone</Notice>);
  expect(screen.getByText("Open to everyone")).toBeTruthy();
  dismiss("Open to everyone");
  expect(screen.queryByText("Open to everyone")).toBeNull();
  // GlimStone holds the dismissal in the page alone, so a reload shows the notice again.
  expect(Object.keys(localStorage).filter((key) => key.startsWith("bv-notice-"))).toEqual([]);
});

it("comes back on screen with every other dismissed notice when they are restored", async () => {
  const show = await load();
  const { dismissedNoticeCount, restoreNotices } = await import("../lib/notice");
  localStorage.setItem("bv-theme", "dark");
  show((Notice) => (
    <>
      <Notice dismissKey="api">Tokens are open</Notice>
      <Notice dismissKey="mcp">Keys are open</Notice>
    </>
  ));
  dismiss("Tokens are open");
  dismiss("Keys are open");
  expect(notices()).toHaveLength(0);
  expect(dismissedNoticeCount()).toBe(2);

  act(() => restoreNotices());
  expect(screen.getByText("Tokens are open")).toBeTruthy();
  expect(screen.getByText("Keys are open")).toBeTruthy();
  expect(dismissedNoticeCount()).toBe(0);
  expect(Object.keys(localStorage)).toEqual(["bv-theme"]);
});

it("restores a notice the browser refused to store", async () => {
  const write = Storage.prototype.setItem;
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(function (this: Storage, key: string, value: string) {
    if (key.startsWith("bv-notice-")) throw new DOMException("refused", "SecurityError");
    write.call(this, key, value);
  });
  const show = await load();
  const { dismissedNoticeCount, restoreNotices } = await import("../lib/notice");
  show((Notice) => <Notice dismissKey="test">Open to everyone</Notice>);
  dismiss("Open to everyone");
  expect(dismissedNoticeCount()).toBe(1);

  act(() => restoreNotices());
  expect(screen.getByText("Open to everyone")).toBeTruthy();
  expect(dismissedNoticeCount()).toBe(0);
});
