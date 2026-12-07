// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { setCloud } from "../../lib/api";
import { I18nProvider, en, useT } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";

type Cloud = Parameters<typeof setCloud>[0];
const sent: Cloud[] = [];
let held: Promise<void> = Promise.resolve();

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  getCloud: () =>
    Promise.resolve({ ok: true, s3KeyId: "AKIAOLD", s3Region: "", restUser: "", s3StorageClass: "", s3SecretSet: true, restPasswordSet: false }),
  setCloud: async (c: Cloud) => {
    sent.push(c);
    await held;
    return { ok: true };
  },
}));

const { CloudCard } = await import("./CloudCard");

function Harness() {
  const { t } = useT();
  return <CloudCard t={t} hueIndex={0} />;
}

async function show() {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <Harness />
        </ToastProvider>
      </I18nProvider>
    );
  });
}

async function pickClass(name: string) {
  await act(async () => {
    fireEvent.click(screen.getByRole("combobox", { name: en["cloud.storageClass.label"] }));
  });
  await act(async () => {
    fireEvent.click(screen.getByRole("option", { name }));
  });
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  sent.length = 0;
  held = Promise.resolve();
});

it("keeps a storage class picked while a typed key id waits to be saved", async () => {
  await show();
  vi.useFakeTimers();
  fireEvent.change(screen.getByLabelText(/AWS_ACCESS_KEY_ID/), { target: { value: "AKIANEW" } });
  await pickClass("GLACIER_IR");
  await act(async () => {
    await vi.advanceTimersByTimeAsync(900);
  });
  expect(sent.at(-1)).toMatchObject({ s3KeyId: "AKIANEW", s3StorageClass: "GLACIER_IR" });
});

it("sends one save at a time", async () => {
  let release: () => void = () => undefined;
  held = new Promise((resolve) => (release = resolve));
  await show();
  await pickClass("GLACIER_IR");
  await pickClass("ONEZONE_IA");
  expect(sent).toHaveLength(1);
  await act(async () => release());
  expect(sent.map((c) => c.s3StorageClass)).toEqual(["GLACIER_IR", "ONEZONE_IA"]);
});
