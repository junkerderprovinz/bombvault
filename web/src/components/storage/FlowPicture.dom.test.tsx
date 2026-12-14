// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";

import type { StorageLocation, StorageLocationSection } from "../../lib/api";
import { I18nProvider } from "../../lib/i18n";
import { flowRows } from "../../lib/storageFlow";
import { FlowPicture } from "./FlowPicture";

afterEach(cleanup);

function location(over: Partial<StorageLocation>): StorageLocation {
  return {
    id: "path:local",
    object: "path",
    kind: "local",
    provider: "",
    backend: "local",
    name: "bombvault",
    where: "/mnt/user/backups/bombvault",
    enabled: true,
    offPremises: false,
    sections: [],
    protection: { immutable: false, testable: false },
    capacity: {},
    ...over,
  } as StorageLocation;
}

const section = (domain: string) => ({ domain, use: "home", enabled: true, own: [] }) as unknown as StorageLocationSection;
const LOCAL = location({ sections: [section("containers"), section("flash")] });
const BOX = location({ id: "destination:box", object: "destination", kind: "offsite", provider: "hetzner", name: "Storage Box", offPremises: true });

function draw(away = BOX) {
  return render(
    <I18nProvider>
      <FlowPicture rows={flowRows([LOCAL, away], {})} locations={[LOCAL, away]} busy={false} pending={null} onToggle={() => {}} onPoint={() => {}} />
    </I18nProvider>,
  );
}

describe("the flow picture", () => {
  it("shows each section as a thing of the kit beside its name", () => {
    const { container } = draw();
    const things = [...container.querySelectorAll(".glim-flow-section .glim-flow-thing")];
    expect(things.length).toBeGreaterThan(0);
    expect(container.querySelector('.glim-flow-section[data-row="containers"] [data-kit="container-body"]')).not.toBeNull();
  });

  it("draws the local and the off-site places as flat bodies, each with a thing of the kit", () => {
    const { container } = draw();
    expect(container.querySelectorAll('[data-part="here"] > g > path.glim-art-fill-stone, [data-part="away"] > g > g > path.glim-art-fill-stone')).toHaveLength(2);
    expect(container.querySelector('.glim-flow-head [data-kit="server-body"]')).not.toBeNull();
    expect(container.querySelector('.glim-flow-name [data-kit="cloud-body"]')).not.toBeNull();
  });

  it("paints an off-site place of a brand in the colour of its logo's tile, with the logo on it", () => {
    const { container } = draw({ ...BOX, provider: "b2", name: "B2" });
    const body = container.querySelector<SVGGElement>('[data-part="away"] .glim-art-brand')!;
    expect(body.style.getPropertyValue("--brand")).toBe("#e21e29");
    expect(container.querySelector('.glim-flow-name [data-kit="cloud-body"]')).toBeNull();
    expect(container.querySelector(".glim-flow-name .glim-flow-brand svg")).not.toBeNull();
  });

  it("lays a flat track under every line that is on", () => {
    const { container } = draw();
    const on = container.querySelectorAll(".glim-flow-on");
    expect(on.length).toBeGreaterThan(0);
    for (const line of on) expect(line.querySelector(".glim-flow-track")).not.toBeNull();
  });
});
