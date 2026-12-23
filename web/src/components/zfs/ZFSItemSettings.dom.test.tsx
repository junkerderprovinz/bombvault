// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { en, I18nProvider, useT } from "../../lib/i18n";
import type { Container, ZFSDatasetPatch, ZFSDatasetView } from "../../lib/api";
import { ToastProvider } from "../../lib/toast";
import { pickOption } from "../selectField.testsupport";

const saved: ZFSDatasetPatch[] = [];
const deleted: string[] = [];

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    listContainers: () =>
      Promise.resolve({ ok: true, containers: [{ name: "db" }, { name: "app" }] as Container[] }),
    previewZFSExcludes: () => Promise.resolve({ ok: true, rows: [] }),
    patchZFSDataset: (_id: string, patch: ZFSDatasetPatch) => {
      saved.push(patch);
      return Promise.resolve({ ok: true });
    },
    deleteBackupsZFSDataset: (id: string) => {
      deleted.push(id);
      return Promise.resolve({ ok: true });
    },
  };
});

const { ZFSItemSettings } = await import("./ZFSItemSettings");

const ITEM = {
  id: "zfs-1",
  dataset: "pool/data",
  members: [],
  excludedChildren: [],
  stopContainers: [],
  excludes: [],
  hookContainer: "db",
  preSnapshot: "",
  postSnapshot: "",
} as unknown as ZFSDatasetView;

function Harness({ item = ITEM }: { item?: ZFSDatasetView }) {
  const { t } = useT();
  return <ZFSItemSettings item={item} t={t} onChanged={() => undefined} series={new Map()} />;
}

afterEach(() => {
  cleanup();
  saved.length = 0;
  deleted.length = 0;
});

it("keeps the hook container picked right after typing a command", async () => {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <Harness />
        </ToastProvider>
      </I18nProvider>,
    );
  });
  await act(async () => {
    fireEvent.change(screen.getByLabelText(en["zfs.preSnapshot"]), { target: { value: "sync" } });
  });
  await pickOption(screen.getByRole("combobox", { name: en["zfs.hookContainer"] }), "app");
  await act(async () => {
    cleanup();
  });
  expect(saved.at(-1)).toEqual({ hookContainer: "app", preSnapshot: "sync", postSnapshot: "" });
});

it("saves a command typed right after picking a hook container with that container", async () => {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <Harness />
        </ToastProvider>
      </I18nProvider>,
    );
  });
  await pickOption(screen.getByRole("combobox", { name: en["zfs.hookContainer"] }), "app");
  await act(async () => {
    fireEvent.change(screen.getByLabelText(en["zfs.preSnapshot"]), { target: { value: "sync" } });
  });
  await act(async () => {
    cleanup();
  });
  expect(saved.at(-1)).toEqual({ hookContainer: "app", preSnapshot: "sync", postSnapshot: "" });
});

it("deletes all backups of the entry on the second press and says what goes", async () => {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <Harness />
        </ToastProvider>
      </I18nProvider>,
    );
  });
  fireEvent.click(screen.getByRole("button", { name: en["snapshots.deleteAll"] }));
  expect(screen.getByText(en["zfs.deleteBackupsWarn"])).toBeTruthy();
  expect(deleted).toEqual([]);
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: new RegExp(en["zfs.deleteBackupsAsk"]) }));
  });
  expect(deleted).toEqual(["zfs-1"]);
});

it("leaves the commands closed while a saved one is hidden", async () => {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <Harness item={{ ...ITEM, preSnapshotSet: true }} />
        </ToastProvider>
      </I18nProvider>,
    );
  });
  const pre = screen.getByLabelText(en["zfs.preSnapshot"]) as HTMLInputElement;
  const post = screen.getByLabelText(en["zfs.postSnapshot"]) as HTMLInputElement;
  expect(pre.placeholder).toBe(en["cloud.secretSet"]);
  expect(post.placeholder).toBe("");
  expect([pre.disabled, post.disabled]).toEqual([true, true]);
  expect((screen.getByRole("combobox", { name: en["zfs.hookContainer"] }) as HTMLButtonElement).disabled).toBe(true);
});
