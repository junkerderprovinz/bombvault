// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";

import type { AnomalyItem } from "../../lib/api";
import { I18nProvider, useT } from "../../lib/i18n";
import { LearningRings } from "./LearningRings";

afterEach(cleanup);

const ITEM = {
  targetId: "c1",
  domain: "container",
  name: "nextcloud",
  scheduled: true,
  learning: { samples: 3, needed: 10, newData: 3, source: 3, duration: 3, noData: false },
  open: { info: 0, warn: 0, alert: 0 },
} as unknown as AnomalyItem;

function Rings() {
  const { t } = useT();
  return <LearningRings items={[ITEM]} t={t} onOpen={() => {}} />;
}

describe("the learning rings", () => {
  it("draw each disc flat with its shade band, with no gradient or shadow", () => {
    const { container } = render(
      <I18nProvider>
        <Rings />
      </I18nProvider>,
    );
    expect(container.querySelector(".glim-art-pop .glim-art-fill-stone")).not.toBeNull();
    expect(container.querySelector("linearGradient, radialGradient, ellipse")).toBeNull();
  });
});
