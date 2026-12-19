// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { en, I18nProvider } from "../../lib/i18n";
import { LabelEditor } from "./LabelEditor";

const remove = (label: string) => en["android.labels.remove"].replace("{label}", label);

function mount(value: string[], onChange: (next: string[]) => void) {
  render(
    <I18nProvider>
      <LabelEditor value={value} onChange={onChange} />
    </I18nProvider>,
  );
}

describe("LabelEditor", () => {
  afterEach(cleanup);

  it("adds a label on Enter and clears the field", () => {
    const onChange = vi.fn();
    mount(["Banking"], onChange);
    const field = screen.getByLabelText(en["android.labels.add"]) as HTMLInputElement;
    fireEvent.change(field, { target: { value: "  work " } });
    fireEvent.keyDown(field, { key: "Enter" });
    expect(onChange).toHaveBeenCalledWith(["Banking", "work"]);
    expect(field.value).toBe("");
  });

  it("does not add a label the app has in any case", () => {
    const onChange = vi.fn();
    mount(["Banking"], onChange);
    const field = screen.getByLabelText(en["android.labels.add"]);
    fireEvent.change(field, { target: { value: "banking" } });
    fireEvent.keyDown(field, { key: "Enter" });
    expect(onChange).not.toHaveBeenCalled();
  });

  it("removes a chip", () => {
    const onChange = vi.fn();
    mount(["Banking", "work"], onChange);
    fireEvent.click(screen.getByRole("button", { name: remove("Banking") }));
    expect(onChange).toHaveBeenCalledWith(["work"]);
  });
});
