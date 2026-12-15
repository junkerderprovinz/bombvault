// @vitest-environment jsdom
// A failed result with a known code reads as one sentence and a next step, with
// the tool's own message folded under "Details". Without a code, or with one
// this client does not know, it reads as the raw reason does today.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { I18nProvider, en } from "../lib/i18n";
import { ERROR_CODES } from "../lib/errorCode";
import { ErrorExplanation } from "./ErrorExplanation";

afterEach(cleanup);

const RAW = "restic snapshots failed: unable to create lock in backend: repository is already locked by PID 12339";

function show(props: { reason: string; code?: string }, router = true) {
  const tree = (
    <I18nProvider>
      <ErrorExplanation {...props} />
    </I18nProvider>
  );
  return render(router ? <MemoryRouter>{tree}</MemoryRouter> : tree);
}

describe("ErrorExplanation", () => {
  it("shows the sentence and the next step of a known code", () => {
    show({ reason: RAW, code: "repo-locked" });
    expect(screen.getByText(en["errorCode.repo-locked.what"])).toBeTruthy();
    expect(screen.getByText(new RegExp(en["errorCode.repo-locked.next"].slice(0, 20)))).toBeTruthy();
  });

  it("keeps the raw error under Details", () => {
    const { container } = show({ reason: RAW, code: "repo-locked" });
    const details = container.querySelector("details");
    expect(details).not.toBeNull();
    expect(details?.open).toBe(false);
    expect(screen.getByText(en["errorCode.details"])).toBeTruthy();
    expect(details?.textContent).toContain("repository is already locked");
    fireEvent.click(screen.getByText(en["errorCode.details"]));
  });

  it("links to the place where the next step is done", () => {
    show({ reason: RAW, code: "wrong-password" });
    const link = screen.getByRole("link");
    expect(link.getAttribute("href")).toBe("/storage");
    expect(link.textContent).toBe(en["errorCode.goTo"].replace("{place}", en["storage.title"]));
  });

  it("shows no link for a code whose next step is not a place in the app", () => {
    show({ reason: "no space left on device", code: "disk-full" });
    expect(screen.queryByRole("link")).toBeNull();
  });

  it("still explains outside a router, without the link", () => {
    show({ reason: RAW, code: "wrong-password" }, false);
    expect(screen.getByText(en["errorCode.wrong-password.what"])).toBeTruthy();
    expect(screen.queryByRole("link")).toBeNull();
  });

  it("shows the raw reason alone when the result has no code", () => {
    const { container } = show({ reason: "something nobody has seen" });
    expect(screen.getByText("something nobody has seen")).toBeTruthy();
    expect(container.querySelector("details")).toBeNull();
  });

  it("shows the raw reason alone for a code it does not know", () => {
    const { container } = show({ reason: "odd failure", code: "from-a-newer-server" });
    expect(screen.getByText("odd failure")).toBeTruthy();
    expect(container.querySelector("details")).toBeNull();
  });

  it("has a sentence and a next step for every code", () => {
    for (const code of Object.keys(ERROR_CODES)) {
      expect(en[`errorCode.${code}.what` as keyof typeof en], code).toBeTruthy();
      expect(en[`errorCode.${code}.next` as keyof typeof en], code).toBeTruthy();
    }
  });
});

describe("the codes of the server", () => {
  it("are the codes this client explains", () => {
    const go = readFileSync(join(dirname(fileURLToPath(import.meta.url)), "../../../internal/errcode/errcode.go"), "utf8");
    const start = go.indexOf("const (");
    const block = go.slice(start, go.indexOf("\n)\n", start));
    const server = [...block.matchAll(/=\s*"([a-z-]+)"/g)].map((m) => m[1]).sort();
    expect(Object.keys(ERROR_CODES).sort()).toEqual(server);
  });
});
