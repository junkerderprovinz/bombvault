// A key stores its client's id, so an id that changes or collides would put the
// wrong mark on keys already made. The rest keeps a button from opening a
// dialog with nothing to copy or a mark that is not there.
import { describe, expect, it } from "vitest";
import { CLOUD_CLIENTS, LOCAL_CLIENTS, OTHER_CLIENT, catalogId, clientById, clientEntry, keyClient, snippetFor, storedId } from "./mcpClients";

const ALL = [...LOCAL_CLIENTS, ...CLOUD_CLIENTS, OTHER_CLIENT];
const input = { origin: "https://tower:3443", endpointPath: "/mcp", key: "<your key>", selfSigned: true };

describe("the client list", () => {
  it("has 28 clients on this computer and 4 in the cloud", () => {
    expect(LOCAL_CLIENTS).toHaveLength(28);
    expect(CLOUD_CLIENTS).toHaveLength(4);
  });

  it("gives every client an id the server stores", () => {
    const ids = ALL.map((c) => c.id);
    expect(new Set(ids).size).toBe(ids.length);
    for (const id of ids) expect(id).toMatch(/^[a-z0-9][a-z0-9-]{0,31}$/);
  });

  it("finds every client in GlimStone's catalog, which draws its tile", () => {
    for (const c of ALL) expect(clientEntry(c), c.id).toBeDefined();
  });

  it("keeps claudeai as the stored id of the web chat the catalog calls claude", () => {
    expect(catalogId("claudeai")).toBe("claude");
    expect(storedId("claude")).toBe("claudeai");
    expect(clientById(storedId("claude"))?.name).toBe("Claude");
    expect(catalogId("claude-code")).toBe("claude-code");
    expect(storedId("claude-code")).toBe("claude-code");
  });

  it("puts only the cloud clients in the catalog's group of web chats", () => {
    for (const c of ALL) expect(clientEntry(c)?.group === "web", c.id).toBe(c.group === "cloud");
  });

  it("has a configuration to copy for every client that gets a setup", () => {
    for (const c of ALL) {
      if (c.oauth) expect(snippetFor(c, input), c.id).toBeUndefined();
      else expect(snippetFor(c, input), c.id).toContain("https://tower:3443/mcp");
    }
  });

  it("sends only the cloud clients to the internet warning", () => {
    expect(CLOUD_CLIENTS.every((c) => c.group === "cloud")).toBe(true);
    expect(LOCAL_CLIENTS.every((c) => c.group === "local")).toBe(true);
  });

  it("finds the client of a stored key, and nothing for none or an unknown one", () => {
    expect(clientById("cursor")?.name).toBe("Cursor");
    expect(clientById("")).toBeUndefined();
    expect(clientById("other")).toBeUndefined();
    expect(clientById("gone")).toBeUndefined();
  });

  it("gives a key without a client the client its label names, whatever the case", () => {
    expect(keyClient({ label: "Claude Desktop" })?.id).toBe("claude-desktop");
    expect(keyClient({ label: " claude desktop " })?.id).toBe("claude-desktop");
    expect(keyClient({ client: "", label: "Cursor" })?.id).toBe("cursor");
  });

  it("keeps the client a key was made for, and leaves a key with another label without one", () => {
    expect(keyClient({ client: "cursor", label: "Claude Desktop" })?.id).toBe("cursor");
    expect(keyClient({ client: "other", label: "Claude Desktop" })).toBeUndefined();
    expect(keyClient({ label: "nightly backup" })).toBeUndefined();
  });
});
