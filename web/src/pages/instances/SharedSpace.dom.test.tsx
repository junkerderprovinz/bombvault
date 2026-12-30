// @vitest-environment jsdom
// What a shared repository saves, drawn as two bars and said in a sentence.
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { I18nProvider, en, useT } from "../../lib/i18n";
import type { SharedSpace as Space } from "../../lib/api";
import { SharedSpace } from "./SharedSpace";

function Shown({ space }: { space?: Space }) {
  const { t } = useT();
  return <SharedSpace t={t} space={space} />;
}

const show = (space?: Space) =>
  render(
    <I18nProvider>
      <Shown space={space} />
    </I18nProvider>,
  ).container;

const widths = (bar: Element) => [...bar.children].map((part) => (part as HTMLElement).style.width);

afterEach(cleanup);

const MB = 1 << 20;

describe("SharedSpace", () => {
  it("says what the repository holds, what it saves and what each server uses", () => {
    show({ at: 1, total: 3 * MB, hosts: [{ host: "bv-1", name: "Tower", bytes: 2 * MB }, { host: "bv-2", name: "", bytes: 2 * MB }] });
    expect(screen.getByText("Holds 3 MB. Kept apart, the 2 servers would need 4 MB. Saved: 1 MB.")).toBeTruthy();
    expect(screen.getByText("Tower uses 2 MB")).toBeTruthy();
    expect(screen.getByText("bv-2 uses 2 MB")).toBeTruthy();
  });

  it("draws each server's part above and what they take together below, on one scale", () => {
    const box = show({ at: 1, total: 3 * MB, hosts: [{ host: "bv-1", name: "Tower", bytes: 3 * MB }, { host: "bv-2", name: "Cube", bytes: MB }] });
    const [apart, together] = box.querySelector("figure > div")!.children;
    expect(widths(apart)).toEqual(["75%", "25%"]);
    expect(widths(together)).toEqual(["75%"]);
  });

  it("keeps the lower bar inside the picture when the shared repository takes more", () => {
    const box = show({ at: 1, total: 5 * MB, hosts: [{ host: "bv-1", name: "Tower", bytes: 4 * MB }] });
    expect(widths(box.querySelector("figure > div")!.children[1])).toEqual(["100%"]);
    expect(screen.getByText(/Saved: 0/)).toBeTruthy();
  });

  it("says so while nothing was measured", () => {
    expect(show().querySelector("figure")).toBeNull();
    expect(screen.getByText(en["sharedUpkeep.notMeasured"])).toBeTruthy();
  });
});
