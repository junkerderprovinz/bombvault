import { describe, expect, it } from "vitest";
import { hostPath } from "./hostPath";

describe("hostPath", () => {
  it("puts a folder below the host mount on a server", () => {
    expect(hostPath("/host/user", "appdata/nextcloud")).toBe("/host/user/appdata/nextcloud");
  });

  it("writes a Windows drive the way Windows does in the desktop app", () => {
    expect(hostPath("", "C/Users/anna/Documents")).toBe("C:\\Users\\anna\\Documents");
    expect(hostPath("", "D")).toBe("D:\\");
  });

  it("keeps a Unix path rooted in the desktop app", () => {
    expect(hostPath("", "home/jonas/Documents")).toBe("/home/jonas/Documents");
  });
});
