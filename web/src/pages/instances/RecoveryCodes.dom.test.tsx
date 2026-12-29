// @vitest-environment jsdom
// The recovery codes open the key deposits, so the windows of the deposits say how many are left and make new ones.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { componentText } from "@glimstone/core";

import type { EncryptionState } from "../../lib/api";
import { I18nProvider, en } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";

const CODES = ["aaaaa-bbbbb-ccccc-ddddd", "eeeee-fffff-ggggg-hhhhh"];
const words = componentText("en").encryptionCard;

let key: EncryptionState;
let me: { password: boolean; via: string };
const typed: (string | undefined)[] = [];
let answers: (string[] | "wrongPassword" | Error)[];

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  getEncryption: () => Promise.resolve(key),
  newEncryptionCodes: (password?: string) => {
    typed.push(password);
    const answer = answers.shift()!;
    return answer instanceof Error ? Promise.reject(answer) : Promise.resolve(answer);
  },
}));
vi.mock("../../lib/signInKit", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/signInKit")>();
  return { ...actual, signIn: { ...actual.signIn, me: () => Promise.resolve({ ok: true, value: me }) } };
});

const { RecoveryCodes } = await import("./RecoveryCodes");

const made = vi.fn();

async function show(count: number) {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <RecoveryCodes count={count} onMade={made} />
        </ToastProvider>
      </I18nProvider>,
    );
  });
}

const row = () => screen.getByTestId("recovery-codes");

async function press(name: string | RegExp, scope: HTMLElement = row()) {
  await act(async () => {
    fireEvent.click(within(scope).getByRole("button", { name }));
  });
}

beforeEach(() => {
  key = { ok: true, offered: true, recoverable: true };
  me = { password: true, via: "password" };
  answers = [CODES];
  typed.length = 0;
  made.mockClear();
});
afterEach(cleanup);

describe("the recovery codes of a deposit", () => {
  it("says how many are left", async () => {
    await show(3);
    expect(row().textContent).toContain("Unused: 3");
  });

  it("makes the first codes on one press and shows them", async () => {
    await show(0);
    await press(words.codesNew);
    expect(typed).toEqual([undefined]);
    const shown = screen.getByRole("dialog", { name: words.codes });
    expect(within(shown).getAllByRole("listitem").map((li) => li.textContent)).toEqual(CODES);
    expect(made).toHaveBeenCalledTimes(1);
    await press(words.saved, shown);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("replaces codes that are left only on the second press", async () => {
    await show(2);
    await press(words.codesAgain);
    expect(typed).toEqual([]);
    await press(words.confirmButton.overwrite);
    expect(typed).toEqual([undefined]);
    expect(screen.getByRole("dialog", { name: words.codes })).toBeTruthy();
  });

  it("asks for the password first while the sign-in is off", async () => {
    me.via = "noSignIn";
    answers = ["wrongPassword", CODES];
    await show(0);
    await press(words.codesNew);
    expect(typed).toEqual([]);
    const field = screen.getByLabelText(words.current);
    fireEvent.change(field, { target: { value: "a guess" } });
    await press(words.codesNew);
    expect(row().textContent).toContain(words.wrong);
    fireEvent.change(field, { target: { value: "kaiserschmarrn" } });
    await press(words.codesNew);
    expect(typed).toEqual(["a guess", "kaiserschmarrn"]);
    expect(screen.getByRole("dialog", { name: words.codes })).toBeTruthy();
  });

  it("says that a password comes first, and offers no button", async () => {
    key.recoverable = false;
    me.password = false;
    await show(0);
    expect(row().textContent).toContain(en["keeper.codesPassword"]);
    expect(within(row()).queryByRole("button", { name: words.codesNew })).toBeNull();
  });

  it("says that the password has to be typed once where it encrypts nothing yet", async () => {
    key.recoverable = false;
    await show(0);
    expect(row().textContent).toContain(en["ownFiles.signInLine"]);
  });

  it("says why no codes were made", async () => {
    answers = [new Error("the disk is full")];
    await show(0);
    await press(words.codesNew);
    expect(screen.getByText("the disk is full")).toBeTruthy();
    expect(made).not.toHaveBeenCalled();
  });
});
