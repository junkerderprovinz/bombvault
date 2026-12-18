// @vitest-environment jsdom
// An export sealed with the stored password wants a sign-in from moments ago.
// The page asks for the password once and sends the export again.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const asked = vi.hoisted(() => vi.fn());
vi.mock("./signInKit", async (importOriginal) => ({ ...(await importOriginal<typeof import("./signInKit")>()), askPassword: asked }));

const { exportSettings } = await import("./api");

const fetchMock = vi.fn();
const again = {
  ok: false,
  status: 403,
  headers: { get: () => "application/json" },
  clone() {
    return this;
  },
  json: () => Promise.resolve({ error: "signInAgain", askPassword: true }),
};
const file = {
  ok: true,
  status: 200,
  headers: { get: (name: string) => (name === "content-disposition" ? 'attachment; filename="s.json"' : null) },
  blob: () => Promise.resolve(new Blob(["{}"])),
};

beforeEach(() => {
  fetchMock.mockReset();
  asked.mockReset();
  vi.stubGlobal("fetch", fetchMock);
  URL.createObjectURL = () => "blob:x";
  URL.revokeObjectURL = () => undefined;
});
afterEach(() => vi.unstubAllGlobals());

describe("an export that wants a fresh sign-in", () => {
  it("asks for the password once and sends the export again", async () => {
    fetchMock.mockResolvedValueOnce(again).mockResolvedValueOnce(file);
    asked.mockResolvedValue(true);
    expect(await exportSettings("")).toBeNull();
    expect(asked).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("stops with the refusal when the password is not given", async () => {
    fetchMock.mockResolvedValue(again);
    asked.mockResolvedValue(false);
    expect(await exportSettings("")).not.toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
