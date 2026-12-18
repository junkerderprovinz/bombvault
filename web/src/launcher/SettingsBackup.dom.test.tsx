// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { useT } from "../lib/i18n";
import type { Request, RestoreStep } from "./bridge";
import { BackupControls } from "./SettingsBackup";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

function Harness({ restore, send }: { restore?: RestoreStep; send: (r: Request) => void }) {
  const { t } = useT();
  return <BackupControls t={t} restore={restore} send={send} />;
}

function typeInto(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

function passwordInputs(): HTMLInputElement[] {
  return [...document.querySelectorAll<HTMLInputElement>('input[type="password"]')];
}

// The repeat field shows once the first one holds something.
function typePassword(value: string, repeat = value) {
  fireEvent.input(passwordInputs()[0]!, { target: { value } });
  fireEvent.change(passwordInputs()[0]!, { target: { value } });
  fireEvent.change(passwordInputs()[1]!, { target: { value: repeat } });
}

describe("the export", () => {
  it("sends the look and no password when none is typed", () => {
    localStorage.setItem("bv-theme", "dark");
    const sent: Request[] = [];
    render(<Harness send={(r) => sent.push(r)} />);

    fireEvent.click(screen.getByRole("button", { name: "Export" }));

    expect(sent).toEqual([{ op: "exportSettings", password: "", launcher: { "bv-theme": "dark" } }]);
  });

  it("sends the password once both entries match", () => {
    const sent: Request[] = [];
    render(<Harness send={(r) => sent.push(r)} />);

    typePassword("correct horse");
    fireEvent.click(screen.getByRole("button", { name: "Export" }));

    expect(sent).toMatchObject([{ op: "exportSettings", password: "correct horse" }]);
  });

  it("sends nothing while the two passwords differ", () => {
    const send = vi.fn();
    render(<Harness send={send} />);

    typePassword("one", "two");

    const button = screen.getByRole("button", { name: "Export" }) as HTMLButtonElement;
    expect(button.disabled).toBe(true);
    fireEvent.click(button);
    expect(send).not.toHaveBeenCalled();
  });

  it("names the protection by whether a password is typed", () => {
    render(<Harness send={() => {}} />);
    expect(screen.getByText("No password")).toBeTruthy();

    typePassword("correct horse");

    expect(screen.getByText("Protected by a password")).toBeTruthy();
  });
});

describe("the restore", () => {
  it("asks the app to pick a file", () => {
    const sent: Request[] = [];
    render(<Harness send={(r) => sent.push(r)} />);

    fireEvent.click(screen.getByRole("button", { name: "Import" }));

    expect(sent).toEqual([{ op: "restoreSettings" }]);
  });

  it("asks for the password of a locked file and hands it to the app", () => {
    const sent: Request[] = [];
    render(<Harness restore={{ stage: "password" }} send={(r) => sent.push(r)} />);

    fireEvent.change(within(screen.getByRole("dialog")).getByLabelText("Password"), { target: { value: "correct horse" } });
    fireEvent.click(screen.getByRole("button", { name: "Restore" }));

    expect(sent).toEqual([{ op: "restorePassword", password: "correct horse" }]);
  });

  it("says when the password was wrong", () => {
    render(<Harness restore={{ stage: "password", wrong: true }} send={() => {}} />);

    expect(screen.getByText("That password doesn't open this file.")).toBeTruthy();
  });

  it("asks for the twelve words when the file holds no secret", () => {
    const sent: Request[] = [];
    render(<Harness restore={{ stage: "words" }} send={(r) => sent.push(r)} />);

    typeInto("Recovery words", "abandon abandon");
    fireEvent.click(screen.getByRole("button", { name: "Restore" }));

    expect(sent).toEqual([{ op: "restoreWords", words: "abandon abandon" }]);
  });

  it("names the refusal of a file of another kind", () => {
    render(<Harness restore={{ stage: "refused", why: "kind" }} send={() => {}} />);

    expect(screen.getByText("This is not a BombVault settings file.")).toBeTruthy();
  });

  it("cancels the restore when the sheet is left", () => {
    const sent: Request[] = [];
    render(<Harness restore={{ stage: "password" }} send={(r) => sent.push(r)} />);

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

    expect(sent).toEqual([{ op: "restoreCancel" }]);
  });
});
