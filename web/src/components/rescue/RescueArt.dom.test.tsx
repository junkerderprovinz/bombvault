// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";

import { CloneArt } from "./RescueArt";

afterEach(cleanup);

describe("CloneArt", () => {
  it("copies one hard disk onto another, each drawn as an open drive", () => {
    const { container } = render(<CloneArt label="Copy a disk" />);
    expect(container.querySelectorAll("[data-kit='drive-platter']")).toHaveLength(2);
    expect(container.querySelector("[data-kit^='cylinder']")).toBeNull();
  });
});
