// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import { useRevealOnScrollUp } from "./revealOnScrollUp";

function Bar({ page, pinned = false }: { page: string; pinned?: boolean }) {
  const { revealed } = useRevealOnScrollUp(page, pinned);
  return revealed ? <div>search</div> : null;
}

let main: HTMLElement;
let now: number;

beforeEach(() => {
  main = document.createElement("main");
  main.id = "bv-main";
  document.body.appendChild(main);
  now = 10_000;
  vi.spyOn(performance, "now").mockImplementation(() => now);
});

afterEach(() => {
  cleanup();
  main.remove();
  vi.restoreAllMocks();
});

const rest = () => (now += 300);
const wheel = (deltaY: number) => act(() => void main.dispatchEvent(new WheelEvent("wheel", { deltaY })));
const finger = (type: "touchstart" | "touchmove", clientY: number) =>
  act(() => void main.dispatchEvent(Object.assign(new Event(type), { touches: [{ clientY }] })));
const scrollTo = (top: number) =>
  act(() => {
    main.scrollTop = top;
    main.dispatchEvent(new Event("scroll"));
  });
const bar = () => screen.queryByText("search");

function open(page = "/settings/general") {
  const view = render(<Bar page={page} />);
  rest();
  return view;
}

it("shows on a scroll up from a page that rests at its top", () => {
  open();
  expect(bar()).toBeNull();
  wheel(40);
  expect(bar()).toBeNull();
  wheel(-40);
  expect(bar()).not.toBeNull();
});

it("leaves alone a reader who scrolls back in the middle of a page", () => {
  open();
  scrollTo(300);
  rest();
  wheel(-40);
  scrollTo(200);
  expect(bar()).toBeNull();
});

it("takes the scroll that reaches the top for reading, and the next one after a rest for a call", () => {
  open();
  scrollTo(300);
  scrollTo(0);
  wheel(-40);
  expect(bar()).toBeNull();
  rest();
  wheel(-40);
  expect(bar()).not.toBeNull();
});

it("shows when a finger pulls a page down that rests at its top", () => {
  open();
  finger("touchstart", 100);
  finger("touchmove", 103);
  expect(bar()).toBeNull();
  finger("touchmove", 140);
  expect(bar()).not.toBeNull();
});

it("ignores a finger that was still scrolling when the page reached its top", () => {
  open();
  scrollTo(300);
  finger("touchstart", 100);
  scrollTo(0);
  rest();
  finger("touchmove", 500);
  expect(bar()).toBeNull();
});

it("goes away on a scroll down and on a page change", () => {
  const { rerender } = open();
  wheel(-40);
  wheel(40);
  expect(bar()).toBeNull();
  wheel(-40);
  scrollTo(40);
  expect(bar()).toBeNull();
  scrollTo(0);
  rest();
  wheel(-40);
  rerender(<Bar page="/settings/look" />);
  expect(bar()).toBeNull();
});

it("ignores a wheel tick too small to be a direction", () => {
  open();
  wheel(-3);
  expect(bar()).toBeNull();
});

it("stays while it is in use", () => {
  const { rerender } = open();
  wheel(-40);
  rerender(<Bar page="/settings/general" pinned />);
  wheel(40);
  expect(bar()).not.toBeNull();
});
