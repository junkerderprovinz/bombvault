// @vitest-environment jsdom
// A settings search result opens its page and marks the row at once, so a
// section that loads its own settings has to be there before they arrive.
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, render } from "@testing-library/react";
import { I18nProvider, en, useT } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";
import { jumpTarget } from "./SettingsSearch";

let answer: "pending" | "failed" = "pending";
const reply = () =>
  answer === "pending" ? new Promise<never>(() => undefined) : Promise.resolve({ ok: false, error: "docker is not reachable" });

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return { ...actual, getIdle: () => reply() };
});

const { IdleSection } = await import("./IdleSection");

function Section() {
  const { t } = useT();
  return <IdleSection t={t} />;
}

async function renderSection() {
  let container!: HTMLElement;
  await act(async () => {
    ({ container } = render(
      <I18nProvider>
        <ToastProvider>
          <Section />
        </ToastProvider>
      </I18nProvider>
    ));
  });
  return container;
}

afterEach(() => {
  cleanup();
  answer = "pending";
});

it("offers the idle section as a search target while its settings load", async () => {
  const root = await renderSection();
  expect(jumpTarget(root, { row: en["idle.title"] })?.getAttribute("data-search-row")).toBe(en["idle.title"]);
});

it("leaves the idle section out when its settings cannot be read", async () => {
  answer = "failed";
  const root = await renderSection();
  expect(jumpTarget(root, { row: en["idle.title"] })).toBeNull();
});

it("lands on a card that appears after its page, and says so when none comes", async () => {
  const { awaitJumpTarget } = await import("./SettingsSearch");
  const root = document.createElement("div");
  document.body.appendChild(root);
  const found = vi.fn();
  const missing = vi.fn();

  awaitJumpTarget(root, { card: "Late card" }, 1000, found, missing);
  const card = document.createElement("section");
  card.setAttribute("data-search-card", "Late card");
  root.appendChild(card);
  await vi.waitFor(() => expect(found).toHaveBeenCalledWith(card));
  expect(missing).not.toHaveBeenCalled();

  vi.useFakeTimers();
  awaitJumpTarget(root, { card: "Never there" }, 1000, found, missing);
  vi.advanceTimersByTime(1000);
  expect(missing).toHaveBeenCalledTimes(1);
  vi.useRealTimers();
  root.remove();
});
