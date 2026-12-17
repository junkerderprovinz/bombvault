// @vitest-environment jsdom
// The desktop app's first start: the way for someone who already has backups
// leads into the emergency wizard.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router-dom";

import { setLabelMode } from "../lib/controls";
import { en, I18nProvider } from "../lib/i18n";
import { FirstStart } from "./FirstStart";

const finishDesktopStart = vi.hoisted(() => vi.fn());
vi.mock("../lib/api", async (importOriginal) => ({ ...(await importOriginal<typeof import("../lib/api")>()), finishDesktopStart }));

function Where() {
  const { pathname, search } = useLocation();
  return <output data-testid="where">{pathname + search}</output>;
}

beforeEach(() => {
  localStorage.clear();
  setLabelMode("buttons", "text");
  finishDesktopStart.mockReset().mockResolvedValue({ ok: true });
});

afterEach(cleanup);

it("opens the emergency wizard for someone who already has backups", async () => {
  render(
    <I18nProvider>
      <MemoryRouter initialEntries={["/"]}>
        <FirstStart onDone={() => undefined} />
        <Where />
      </MemoryRouter>
    </I18nProvider>
  );
  fireEvent.click(screen.getByText(en["welcome.haveBackups"]));
  await waitFor(() => expect(screen.getByTestId("where").textContent).toBe("/restore?emergency=access"));
  expect(finishDesktopStart).toHaveBeenCalledOnce();
});
