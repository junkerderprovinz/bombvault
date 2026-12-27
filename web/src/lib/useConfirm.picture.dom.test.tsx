// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { en, I18nProvider } from "./i18n";
import { useConfirm, type ConfirmOptions } from "./useConfirm";

const QUESTION = "Delete every copy of nginx in B2?";
const MESSAGE = `${QUESTION} Copies: 7.`;

// The app keeps the first list it gets, so both widths answer through one.
let desktop = true;
const media = {
  get matches() {
    return desktop;
  },
  addEventListener() {},
  removeEventListener() {},
};

function Harness({ options }: { options: ConfirmOptions }) {
  const { confirm, confirmDialog } = useConfirm();
  return (
    <>
      <button type="button" onClick={() => void confirm(MESSAGE, options)}>
        open
      </button>
      {confirmDialog}
    </>
  );
}

async function ask(options: ConfirmOptions) {
  vi.stubGlobal("matchMedia", () => media);
  render(
    <I18nProvider>
      <Harness options={options} />
    </I18nProvider>,
  );
  await act(async () => {
    fireEvent.click(screen.getByText("open"));
  });
  return screen.getByRole("dialog");
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("a question with a picture", () => {
  describe.each([
    ["the window", true],
    ["the phone sheet", false],
  ])("in %s", (_, wide) => {
    beforeEach(() => {
      desktop = wide;
    });

    it("leads with the picture and takes the question as its name", async () => {
      const dialog = await ask({ picture: <svg data-testid="art" />, extra: <p>B2: about 40</p> });
      const art = within(dialog).getByTestId("art");
      const heading = within(dialog).getByRole("heading", { name: QUESTION });
      expect(art.compareDocumentPosition(heading) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
      expect(screen.getByRole("dialog", { name: QUESTION, description: "Copies: 7." })).toBe(dialog);
      expect(within(dialog).getByText("B2: about 40")).toBeTruthy();
    });

    it("shows its own quieter line and an option beside the answers", async () => {
      const dialog = await ask({ picture: <svg />, sub: "They cannot be brought back.", start: <label>Quiet</label> });
      expect(within(dialog).getByText("They cannot be brought back.").className).toContain("glim-window-sub");
      expect(within(dialog).queryByText("Copies: 7.")).toBeNull();
      expect(within(dialog).getByText("Quiet")).toBeTruthy();
    });

    it("keeps the title and the whole message without a picture", async () => {
      const dialog = await ask({});
      expect(screen.getByRole("dialog", { name: en["confirmDialog.title"], description: MESSAGE })).toBe(dialog);
      expect(dialog.querySelector(".glim-window-picture")).toBeNull();
    });
  });
});
