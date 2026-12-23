// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { en, I18nProvider, useT } from "../../lib/i18n";
import type { Container } from "../../lib/api";
import { ToastProvider } from "../../lib/toast";

const saved: [string, string][] = [];
let signInOff = false;

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    openedWithoutSignIn: () => signInOff,
    setContainerHooks: (_name: string, pre: string, post: string) => {
      saved.push([pre, post]);
      return Promise.resolve({ ok: true });
    },
  };
});

const { HooksEditor } = await import("./HooksEditor");

function Harness({ container }: { container: Partial<Container> }) {
  const { t } = useT();
  return <HooksEditor container={{ name: "web", preHook: "", postHook: "", ...container } as Container} open t={t} />;
}

const editor = (container: Partial<Container>) => (
  <I18nProvider>
    <ToastProvider>
      <Harness container={container} />
    </ToastProvider>
  </I18nProvider>
);

const renderEditor = (container: Partial<Container>) => render(editor(container));

const field = (label: "hooks.pre" | "hooks.post") => screen.getByLabelText(en[label]) as HTMLInputElement;

beforeEach(() => {
  vi.useFakeTimers();
  signInOff = false;
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  saved.length = 0;
});

it("says that a hidden command is saved and leaves both fields closed", () => {
  signInOff = true;
  renderEditor({ preHookSet: true, postHookSet: false });
  expect(field("hooks.pre").placeholder).toBe(en["cloud.secretSet"]);
  expect(field("hooks.post").placeholder).not.toBe(en["cloud.secretSet"]);
  expect([field("hooks.pre").disabled, field("hooks.post").disabled]).toEqual([true, true]);
  expect(screen.getByText(en["auth.signInOff"])).toBeTruthy();
});

it("saves both commands where they are shown", async () => {
  renderEditor({ preHook: "dump", preHookSet: true, postHookSet: false });
  fireEvent.change(field("hooks.post"), { target: { value: "clean" } });
  await act(async () => {
    vi.advanceTimersByTime(1000);
  });
  expect(saved).toEqual([["dump", "clean"]]);
  expect(screen.queryByText(en["auth.signInOff"])).toBeNull();
});

it("stays closed on blank fields when the commands arrive later", () => {
  const { rerender } = renderEditor({ preHookSet: true });
  rerender(editor({ preHookSet: true, preHook: "dump" }));
  expect([field("hooks.pre").value, field("hooks.post").disabled]).toEqual(["", true]);
});
