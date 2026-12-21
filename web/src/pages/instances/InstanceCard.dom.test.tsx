// @vitest-environment jsdom
import { afterEach, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { InstanceCard } from "./InstanceCard";

afterEach(cleanup);

const card = () => document.querySelector<HTMLElement>("[data-instance]")!;
const tile = () => card().querySelector<HTMLElement>('[data-new="instances-card-logo"]')!;
const nameColumn = () => screen.getByText("Tower").closest("[data-instance-text]");

it("stands the logo on a tile the card's whole height at its start, as a connected service does", () => {
  render(<InstanceCard cardKey="t" name="Tower" kind="app" caption="Container" actions={<button type="button">Remove</button>} index={0} />);
  expect(card().firstElementChild).toBe(tile());
  expect(tile().className).toContain("row-span-3");
  expect(tile().contains(screen.getByText("Tower"))).toBe(false);
  expect(tile().contains(screen.getByRole("button", { name: "Remove" }))).toBe(false);
});

it("puts the actions along the foot beside the tile, under what the card holds", () => {
  render(
    <InstanceCard cardKey="t" name="Tower" kind="member" actions={<button type="button">Remove</button>} index={0}>
      <p>roles</p>
    </InstanceCard>,
  );
  const foot = screen.getByRole("button", { name: "Remove" }).parentElement!;
  expect(nameColumn()?.contains(foot)).toBe(false);
  expect(foot.className).toContain("row-start-3");
  expect(screen.getByText("roles").parentElement!.className).toContain("row-start-2");
});
