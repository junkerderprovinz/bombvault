// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, screen, within } from "@testing-library/react";
import { componentText } from "@glimstone/core";
import { useLocation } from "react-router-dom";
import { en } from "../../lib/i18n";
import { renderWithProviders } from "../../lib/placement.testsupport";

const api = vi.hoisted(() => ({
  exportSettings: vi.fn(),
  importSettingsPreview: vi.fn(),
  getEncryption: vi.fn(),
}));

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  ...api,
}));

const { SettingsPortabilityCard } = await import("./SettingsPortabilityCard");
const { useT } = await import("../../lib/i18n");

const words = componentText("en").autoBackupCard;
const onCredentials = vi.fn();

function Harness({ credentials }: { credentials: boolean }) {
  const { t } = useT();
  return (
    <>
      <SettingsPortabilityCard
        t={t}
        applyImport={async () => ({ ok: true })}
        credentials={credentials}
        onCredentials={onCredentials}
      />
      <output data-testid="where">{useLocation().pathname}</output>
    </>
  );
}

async function show({ password, credentials = true }: { password: boolean; credentials?: boolean }) {
  api.getEncryption.mockResolvedValue({ ok: true, exportLocked: password });
  renderWithProviders(<Harness credentials={credentials} />);
  await act(async () => {});
}

const band = () => within(screen.getByTestId("export-guard"));
const credentialsSwitch = () => band().getByRole("switch", { name: words.credentials });
const button = (name: string) => screen.getByRole("button", { name }) as HTMLButtonElement;

async function pressExport() {
  await act(async () => {
    fireEvent.click(button(en["settingsIO.exportButton"]));
  });
}

beforeEach(() => {
  api.exportSettings.mockReset().mockResolvedValue(null);
  onCredentials.mockReset();
});
afterEach(cleanup);

describe("the protection band with a password", () => {
  it("says that the credentials go in, and turns them off", async () => {
    await show({ password: true });
    expect(band().getByText(en["settingsIO.guarded"])).toBeTruthy();
    expect(band().getByText(words.carried)).toBeTruthy();
    expect(credentialsSwitch().getAttribute("aria-checked")).toBe("true");
    fireEvent.click(credentialsSwitch());
    expect(onCredentials).toHaveBeenCalledWith(false);
    expect(band().queryByRole("button", { name: en["auth.setPassword"] })).toBeNull();
  });

  it("says that the credentials stay out while they are off", async () => {
    await show({ password: true, credentials: false });
    expect(band().getByText(en["settingsIO.guarded"])).toBeTruthy();
    expect(band().getByText(words.leftOut)).toBeTruthy();
    expect(credentialsSwitch().getAttribute("aria-checked")).toBe("false");
  });
});

describe("the protection band without a password", () => {
  it("keeps the credentials off and says why", async () => {
    await show({ password: false });
    expect(band().getByText(words.open)).toBeTruthy();
    expect(credentialsSwitch().getAttribute("aria-checked")).toBe("false");
    expect(credentialsSwitch().getAttribute("aria-disabled")).toBe("true");
    expect(document.getElementById(credentialsSwitch().getAttribute("aria-describedby")!)?.textContent).toBe(
      en["settingsIO.credentialsWaiting"]
    );
    fireEvent.click(credentialsSwitch());
    expect(onCredentials).not.toHaveBeenCalled();
  });

  it("leads to the page that sets one", async () => {
    await show({ password: false });
    fireEvent.click(band().getByRole("button", { name: en["auth.setPassword"] }));
    expect(screen.getByTestId("where").textContent).toBe("/settings/security");
  });
});

describe("an export", () => {
  it.each([true, false])("starts without a question, password set: %s", async (password) => {
    await show({ password });
    await pressExport();
    expect(api.exportSettings).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("shows a refusal on the card", async () => {
    api.exportSettings.mockResolvedValue("Sign in first.");
    await show({ password: true });
    await pressExport();
    expect(screen.getByRole("alert").textContent).toBe("Sign in first.");
  });
});
