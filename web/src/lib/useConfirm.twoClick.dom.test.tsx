// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { I18nProvider } from "./i18n";
import { useConfirm } from "./useConfirm";

function Harness({ onResult }: { onResult: (ok: boolean) => void }) {
  const { confirm, confirmDialog } = useConfirm();
  const ask = () => void confirm("Delete it?", { confirmLabel: "Delete", twoClick: true }).then(onResult);
  return (
    <>
      <button type="button" onClick={ask}>
        open
      </button>
      {confirmDialog}
    </>
  );
}

function renderHarness(onResult = vi.fn()) {
  render(
    <I18nProvider>
      <Harness onResult={onResult} />
    </I18nProvider>
  );
  return onResult;
}

describe("useConfirm with a second click", () => {
  afterEach(cleanup);

  it("asks on the first click and settles on the second", async () => {
    const onResult = renderHarness();
    fireEvent.click(screen.getByText("open"));
    fireEvent.click(await screen.findByRole("button", { name: "Delete" }));
    expect(onResult).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Really delete?" }));
    await waitFor(() => expect(onResult).toHaveBeenCalledWith(true));
  });

  it("shows no field to type into", async () => {
    renderHarness();
    fireEvent.click(screen.getByText("open"));
    await screen.findByRole("button", { name: "Delete" });
    expect(screen.queryByRole("textbox")).toBeNull();
  });

  it("keeps the window open when Escape only takes the question back", async () => {
    const onResult = renderHarness();
    fireEvent.click(screen.getByText("open"));
    fireEvent.click(await screen.findByRole("button", { name: "Delete" }));
    fireEvent.keyDown(screen.getByRole("button", { name: "Really delete?" }), { key: "Escape" });
    expect(screen.getByRole("button", { name: "Delete" })).toBeTruthy();
    expect(onResult).not.toHaveBeenCalled();
  });

  it("asks again from rest every time", async () => {
    renderHarness();
    fireEvent.click(screen.getByText("open"));
    fireEvent.click(await screen.findByRole("button", { name: "Delete" }));
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    fireEvent.click(screen.getByText("open"));
    expect(await screen.findByRole("button", { name: "Delete" })).toBeTruthy();
  });
});
