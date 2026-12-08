import { describe, expect, it } from "vitest";
import { folderExample, hostPath } from "./hostPath";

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

describe("folderExample", () => {
  it("follows the system the instance reports", () => {
    expect(folderExample("Windows 11")).toBe("C/Users/Name/Documents");
    expect(folderExample("windows")).toBe("C/Users/Name/Documents");
    expect(folderExample("Debian GNU/Linux 12 (bookworm)")).toBe("home/name/Documents");
    expect(folderExample("linux")).toBe("home/name/Documents");
    expect(folderExample("darwin")).toBe("Users/name/Documents");
  });

  it("shows nothing until the system is known", () => {
    expect(folderExample("")).toBe("");
  });
});
