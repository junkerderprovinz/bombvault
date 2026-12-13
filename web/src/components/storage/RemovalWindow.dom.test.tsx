// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { LocationRemoval, StorageLocation } from "../../lib/api";
import { I18nProvider } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  previewLocationRemoval: vi.fn(),
  previewLocationErasure: vi.fn(),
  removeLocation: vi.fn(),
}));

const api = await import("../../lib/api");
const { RemovalWindow } = await import("./RemovalWindow");

const VAULT: StorageLocation = {
  id: "destination:v", object: "destination", kind: "offsite", provider: "drive", backend: "rclone", name: "Vault", where: "rclone:vault:bv",
  enabled: true, offPremises: true, sections: [], protection: { immutable: false, testable: false }, capacity: {},
};

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

it("keeps a storage location that holds an own folder and says where to move it", async () => {
  const removal: LocationRemoval = {
    sections: [
      {
        domain: "containers", use: "home", targetId: "", repo: "rclone:vault:bv/containers", folder: "containers",
        primary: false, appendOnly: false, entries: 0, backups: 0, listedAt: 0, lastCopyAt: 0,
      },
    ],
  };
  vi.mocked(api.previewLocationRemoval).mockResolvedValue({ ok: true, removal });

  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <RemovalWindow location={VAULT} onClose={() => {}} onRemoved={() => {}} />
        </ToastProvider>
      </I18nProvider>
    );
  });

  const alert = screen.getByRole("alert");
  expect(alert.textContent).toContain("The own folder of a section lies here.");
  expect(alert.textContent).toContain("Containers");
  expect(screen.queryByRole("radiogroup")).toBeNull();
  expect((screen.getByRole("button", { name: "Remove storage location" }) as HTMLButtonElement).disabled).toBe(true);
});

it("says what goes with the location without asking the title's question again", async () => {
  vi.mocked(api.previewLocationRemoval).mockResolvedValue({ ok: true, removal: { sections: [] } });

  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <RemovalWindow location={VAULT} onClose={() => {}} onRemoved={() => {}} />
        </ToastProvider>
      </I18nProvider>
    );
  });

  expect(screen.getByText("Remove Vault?")).toBeTruthy();
  expect(screen.getByText("The rclone remote or credential set it brought along is removed with it.")).toBeTruthy();
});

it("names the busy section when a removal has to wait for it", async () => {
  const removal: LocationRemoval = {
    sections: [
      {
        domain: "vms", use: "copy", targetId: "t1", repo: "rclone:vault:bv/vms",
        primary: false, appendOnly: false, entries: 1, backups: 2, listedAt: 0, lastCopyAt: 0,
      },
    ],
  };
  vi.mocked(api.previewLocationRemoval).mockResolvedValue({ ok: true, removal });
  vi.mocked(api.removeLocation).mockResolvedValue({ ok: false, code: "domain-busy", error: "a backup is currently running", domain: "vms" });

  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <RemovalWindow location={VAULT} onClose={() => {}} onRemoved={() => {}} />
        </ToastProvider>
      </I18nProvider>
    );
  });
  await act(async () => {
    screen.getByRole("button", { name: "Remove storage location" }).click();
  });

  expect(
    screen.getByText("Nothing was removed, because another task is using VMs right now, such as a backup, a copy or a check. Try again when it has finished.")
  ).toBeTruthy();
});

it("says a backup holds the section when the refusal names it", async () => {
  const removal: LocationRemoval = {
    sections: [
      {
        domain: "vms", use: "copy", targetId: "t1", repo: "rclone:vault:bv/vms",
        primary: false, appendOnly: false, entries: 1, backups: 2, listedAt: 0, lastCopyAt: 0,
      },
    ],
  };
  vi.mocked(api.previewLocationRemoval).mockResolvedValue({ ok: true, removal });
  vi.mocked(api.removeLocation).mockResolvedValue({
    ok: false, code: "domain-busy", error: "a backup is running on vms; try again when it finishes", domain: "vms", busyWith: "backup",
  });

  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <RemovalWindow location={VAULT} onClose={() => {}} onRemoved={() => {}} />
        </ToastProvider>
      </I18nProvider>
    );
  });
  await act(async () => {
    screen.getByRole("button", { name: "Remove storage location" }).click();
  });

  expect(screen.getByText("VMs is being backed up right now. Try again when the backup has finished.")).toBeTruthy();
});

it("tells which switch the delete button waits for once the name is typed", async () => {
  const removal: LocationRemoval = { sections: [] };
  vi.mocked(api.previewLocationRemoval).mockResolvedValue({ ok: true, removal });
  vi.mocked(api.previewLocationErasure).mockResolvedValue({
    ok: true,
    erasure: {
      removal,
      sections: [{ domain: "containers", targetId: "", repo: "rclone:vault:bv/containers", backups: 191, entries: 27 }],
      backups: 191,
      entries: 27,
      backupsOnlyThere: 1,
      lastCopies: [{ domain: "containers", identity: "container:flash", backups: 1 }],
      key: "k",
    },
  });

  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <RemovalWindow location={VAULT} onClose={() => {}} onRemoved={() => {}} />
        </ToastProvider>
      </I18nProvider>
    );
  });
  await act(async () => {
    fireEvent.click(screen.getByText("Remove storage location and delete the backups there"));
  });
  fireEvent.change(screen.getByLabelText("Type Vault to confirm"), { target: { value: "Vault" } });

  const action = screen.getByRole("button", { name: "Remove and delete" }) as HTMLButtonElement;
  expect(action.disabled).toBe(true);
  expect(screen.getByText("The button stays off until this switch is on.")).toBeTruthy();

  fireEvent.click(screen.getByRole("switch", { name: "Delete these as well" }));
  expect(action.disabled).toBe(false);
  expect(screen.queryByText("The button stays off until this switch is on.")).toBeNull();
});
