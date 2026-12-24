// @vitest-environment jsdom
// A settings search result opens its page and marks the card at once, so a
// card that loads its own settings has to be there before they arrive.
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

const { IdleCard } = await import("./IdleCard");

function Cards() {
  const { t } = useT();
  return <IdleCard t={t} />;
}

async function renderCards() {
  let container!: HTMLElement;
  await act(async () => {
    ({ container } = render(
      <I18nProvider>
        <ToastProvider>
          <Cards />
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

it("offers the idle card as a search target while its settings load", async () => {
  const root = await renderCards();
  expect(jumpTarget(root, { card: en["idle.title"], row: en["unitFields.idleCpu"] })?.getAttribute("data-search-card")).toBe(en["idle.title"]);
});

it("leaves the idle card out when its settings cannot be read", async () => {
  answer = "failed";
  const root = await renderCards();
  expect(jumpTarget(root, { card: en["idle.title"] })).toBeNull();
});

it("lands on a card GlimStone draws, and on a marked row inside it", () => {
  const root = document.createElement("div");
  root.innerHTML = `<div data-signin-card="signIn"><div data-search-row="Address"></div></div><div data-signin-card="sessions"></div>`;
  const [signIn, sessions] = root.children;
  expect(jumpTarget(root, { card: "Sign-in", signInCard: "signIn", row: "Password" })).toBe(signIn);
  expect(jumpTarget(root, { card: "Sign-in", signInCard: "signIn", row: "Address" })).toBe(signIn!.firstElementChild);
  expect(jumpTarget(root, { card: "Sessions", signInCard: "sessions" })).toBe(sessions);
  expect(jumpTarget(root, { card: "Accounts", signInCard: "accounts" })).toBeNull();
  root.innerHTML = `<div data-glim="ListCard" data-glim-title="Repositories"></div>`;
  expect(jumpTarget(root, { card: "Repositories" })).toBe(root.firstElementChild);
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
