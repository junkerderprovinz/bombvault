// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";

import { BackupArt, CloneArt, RestoreArt } from "./RescueArt";

afterEach(cleanup);

describe("CloneArt", () => {
  it("copies one hard disk onto another, each drawn as an open drive", () => {
    const { container } = render(<CloneArt label="Copy a disk" />);
    expect(container.querySelectorAll("[data-kit='drive-platter']")).toHaveLength(2);
    expect(container.querySelector("[data-kit^='cylinder']")).toBeNull();
  });

  it.each([
    ["restore", RestoreArt],
    ["stick backup", BackupArt],
  ])("shows an open drive in the %s picture and no cylinder", (_name, Art) => {
    const { container } = render(<Art label="Picture" />);
    expect(container.querySelectorAll("[data-kit='drive-platter']")).toHaveLength(1);
    expect(container.querySelectorAll("[data-kit='drive-arm']")).toHaveLength(1);
    expect(container.querySelector("[data-kit^='cylinder']")).toBeNull();
  });
});
