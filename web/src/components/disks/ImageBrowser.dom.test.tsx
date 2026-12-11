// @vitest-environment jsdom
// An image can hold a million files, so the browser asks for one folder at a
// time as it opens, and for the rest of a big folder only when asked.
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { en } from "../../lib/i18n";
import { ImageBrowser } from "./ImageBrowser";

const toasts = vi.hoisted(() => [] as string[]);
vi.mock("../../lib/toast", () => ({ useToast: () => ({ push: (text: string) => toasts.push(text) }) }));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  toasts.length = 0;
  localStorage.removeItem("bv-platform");
});

const pages: Record<string, { files: { path: string; type: "dir" | "file"; size?: number }[]; next: string }> = {
  "": { files: [{ path: "/C", type: "dir" }], next: "" },
  "/C": { files: [{ path: "/C/Users", type: "dir" }, { path: "/C/a.txt", type: "file", size: 1 }], next: "a.txt" },
  "/C|a.txt": { files: [{ path: "/C/b.txt", type: "file", size: 1 }], next: "" },
};

it("lists a folder when it opens and the rest of a big folder on request", async () => {
  const asked: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      const q = new URL(url, "http://x").searchParams;
      const key = (q.get("path") ?? "") + (q.get("after") ? "|" + q.get("after") : "");
      asked.push(key);
      return new Response(JSON.stringify({ ok: true, ...pages[key] }));
    }),
  );
  render(<ImageBrowser images={[{ id: "img1", at: 1 } as never]} hostMountRoot="" />);

  await screen.findByRole("checkbox", { name: "/C" });
  expect(asked).toEqual([""]);
  fireEvent.click(screen.getByRole("button", { name: "expand" }));
  await screen.findByRole("checkbox", { name: "/C/a.txt" });
  expect(asked).toEqual(["", "/C"]);
  expect(screen.queryByRole("checkbox", { name: "/C/b.txt" })).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: en["common.loadMore"] }));
  await screen.findByRole("checkbox", { name: "/C/b.txt" });
  await waitFor(() => expect(screen.queryByRole("button", { name: en["common.loadMore"] })).toBeNull());
  expect(asked).toEqual(["", "/C", "/C|a.txt"]);
});

it("names the folder behind a link and where it points when the copy is refused", async () => {
  localStorage.setItem("bv-platform", "desktop");
  const at = "C:\\Users\\Public\\Restored";
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      if (init?.method === "POST")
        return new Response(JSON.stringify({ ok: false, code: "link-out-of-mount", error: "the server's words", at, suggest: "D:\\Restored" }));
      return new Response(JSON.stringify({ ok: true, files: [{ path: "/C", type: "dir" }], next: "" }));
    }),
  );
  render(<ImageBrowser images={[{ id: "img1", at: 1 } as never]} hostMountRoot="" />);

  fireEvent.click(await screen.findByRole("checkbox", { name: "/C" }));
  fireEvent.change(screen.getByPlaceholderText(en["disks.extractPlaceholder"]), { target: { value: "C/Users/Public/Restored" } });
  fireEvent.click(screen.getByRole("button", { name: en["disks.extractCount"].split("|")[0].replace("one=", "").replace("{n}", "1") }));

  const said = en["placementCode.linkOutOfMountDesktop"].replace("{folder}", `\u2066${at}\u2069`).replace("{path}", "\u2066D:\\Restored\u2069");
  await waitFor(() => expect(toasts).toEqual([said]));
});
