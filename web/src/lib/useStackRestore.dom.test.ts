// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, renderHook } from "@testing-library/react";

vi.mock("./api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./api")>();
  return {
    ...actual,
    listRuns: vi.fn(),
    restoreStack: vi.fn(),
  };
});

vi.mock("./progress", () => ({ useProgress: () => ({}) }));

const api = await import("./api");
const listRuns = vi.mocked(api.listRuns);
const restoreStack = vi.mocked(api.restoreStack);
const { useStackRestore } = await import("./useStackRestore");

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

it("does not start a restore it could not tell apart from earlier ones", async () => {
  listRuns.mockRejectedValue(new Error("offline"));
  restoreStack.mockResolvedValue({ ok: true });
  const { result } = renderHook(() => useStackRestore("media", ["db", "app"]));
  await act(async () => {
    await expect(result.current.start({ source: "local", startInOrder: true })).rejects.toThrow("offline");
  });
  expect(restoreStack).not.toHaveBeenCalled();
  expect(result.current.started).toBe(false);
});
