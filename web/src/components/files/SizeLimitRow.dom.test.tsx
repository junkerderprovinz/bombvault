// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { SizeLimitRow } from "./SizeLimitRow";

afterEach(cleanup);

test("the arrow of the unit list is the only one in the size field", () => {
  render(<SizeLimitRow value={{ value: "500", unit: "MB" }} onChange={() => {}} />);
  const field = screen.getByRole("spinbutton");
  expect(field.parentElement!.querySelectorAll("button")).toHaveLength(0);
  expect(field.closest(".glim-unit")!.querySelectorAll("button, [role=combobox]")).toHaveLength(1);
});
