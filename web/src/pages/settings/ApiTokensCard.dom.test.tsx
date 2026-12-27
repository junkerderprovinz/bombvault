// @vitest-environment jsdom
// A token the card hands out is gone from the server once the panel closes, so
// the cases worth pinning are the ones where it must refuse to mint, the one
// place the token shows, and the log naming routes rather than MCP tools.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { en } from "../../lib/i18n";
import type { ApiTokensResponse, McpKeyView } from "../../lib/api";
import { splitLead } from "../../lib/splitLead";

const listApiTokens = vi.fn();
const createApiToken = vi.fn();
const getApiTokenActivity = vi.fn();
const revokeApiToken = vi.fn();
const purgeApiToken = vi.fn();
const rotateApiToken = vi.fn();

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    listApiTokens: () => listApiTokens(),
    createApiToken: (...a: unknown[]) => createApiToken(...a),
    getApiTokenActivity: (...a: unknown[]) => getApiTokenActivity(...a),
    revokeApiToken: (...a: unknown[]) => revokeApiToken(...a),
    purgeApiToken: (...a: unknown[]) => purgeApiToken(...a),
    rotateApiToken: (...a: unknown[]) => rotateApiToken(...a),
  };
});

vi.mock("../../lib/toast", () => ({
  useToast: () => ({ push: () => {} }),
}));

const { ApiTokensCard } = await import("./ApiTokensCard");

function token(over: Partial<McpKeyView> = {}): McpKeyView {
  return {
    id: "t1",
    viaOAuth: false,
    label: "Uptime Kuma",
    hint: "x9Qa",
    canStartBackups: false,
    createdAt: 1_700_000_000,
    rotatedAt: 0,
    lastUsedAt: 0,
    lastUsedFrom: "",
    revokedAt: 0,
    revokedReason: "",
    client: "",
    inUse: false,
    unusable: "",
    callsToday: 0,
    ...over,
  };
}

function payload(over: Partial<ApiTokensResponse> = {}): ApiTokensResponse {
  return {
    ok: true,
    basePath: "/api/v1/",
    openapiPath: "/api/v1/openapi.json",
    limit: 10,
    authEnabled: true,
    startsPerHour: 12,
    cooldownMinutes: 15,
    itemStartsPerDay: 4,
    tokens: [],
    revoked: [],
    ...over,
  };
}

async function renderCard(answer: ApiTokensResponse) {
  listApiTokens.mockReset();
  listApiTokens.mockResolvedValue(answer);
  render(<ApiTokensCard hueIndex={0} />, { wrapper: MemoryRouter });
  await waitFor(() => expect(listApiTokens).toHaveBeenCalled());
}

beforeEach(() => {
  createApiToken.mockReset();
  getApiTokenActivity.mockReset();
  revokeApiToken.mockReset();
  purgeApiToken.mockReset();
  rotateApiToken.mockReset();
});

afterEach(cleanup);

describe("ApiTokensCard", () => {
  it("creates a read-only token unless asked for more and shows it once", async () => {
    await renderCard(payload());
    createApiToken.mockResolvedValue({ ok: true, key: "bvapi_secret", item: token({ id: "t2", hint: "cret" }) });
    listApiTokens.mockResolvedValue(payload({ tokens: [token({ id: "t2", hint: "cret" })] }));

    fireEvent.click(await screen.findByRole("button", { name: new RegExp(en["api.createToken"]) }));
    fireEvent.change(await screen.findByLabelText(en["api.labelLabel"]), { target: { value: "Uptime Kuma" } });
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: new RegExp(en["api.createToken"]) }));

    await waitFor(() => expect(createApiToken).toHaveBeenCalledWith("Uptime Kuma", false));
    expect(await screen.findByDisplayValue("bvapi_secret")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: new RegExp(en["mcp.dismissKey"]) }));
    await waitFor(() => expect(screen.queryByDisplayValue("bvapi_secret")).toBeNull());
  });

  it("asks for a sign-in at this instance when the phone app's session may not create a token", async () => {
    await renderCard(payload());
    createApiToken.mockResolvedValue({ ok: false, code: "own-login-needed", error: "sign in at this instance's web interface" });
    fireEvent.click(await screen.findByRole("button", { name: new RegExp(en["api.createToken"]) }));
    fireEvent.change(await screen.findByLabelText(en["api.labelLabel"]), { target: { value: "Uptime Kuma" } });
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: new RegExp(en["api.createToken"]) }));
    await waitFor(() => expect(screen.getAllByRole("dialog")).toHaveLength(2));
    const ask = screen.getAllByRole("dialog")[1];
    expect(ask.textContent).toContain(splitLead(en["secrets.ownLoginNeeded"]).question);
    expect(within(ask).getByRole("button", { name: en["secrets.signInHere"] })).toBeTruthy();
    expect(screen.queryByText("sign in at this instance's web interface")).toBeNull();
  });

  it("mints without a password and says that anyone who opens the page can", async () => {
    vi.stubGlobal("location", new URL("https://backup.example.com/settings"));
    await renderCard(payload({ authEnabled: false }));
    await screen.findByText(en["api.noPasswordWarning"]);
    expect(screen.getByRole("button", { name: new RegExp(en["api.createToken"]) })).toBeTruthy();
  });

  it("leads Set password to the field on the Security page", async () => {
    listApiTokens.mockReset();
    listApiTokens.mockResolvedValue(payload({ authEnabled: false }));
    function Where() {
      const at = useLocation();
      return <output data-testid="where">{at.pathname + at.hash}</output>;
    }
    render(
      <MemoryRouter initialEntries={["/settings/integrations"]}>
        <ApiTokensCard hueIndex={0} />
        <Where />
      </MemoryRouter>
    );
    fireEvent.click(await screen.findByRole("button", { name: en["mcp.setPassword"] }));
    expect(screen.getByTestId("where").textContent).toBe("/settings/security");
  });

  it("names the route a logged call reached", async () => {
    await renderCard(payload({ tokens: [token({ lastUsedAt: 1_700_000_100 })] }));
    getApiTokenActivity.mockResolvedValue({
      ok: true,
      runs: [],
      events: [
        { at: 1_700_000_100, tool: "start_domain_backup", outcome: "not_permitted", runId: "" },
      ],
    });
    fireEvent.click(await screen.findByRole("button", { name: new RegExp(en["mcp.log"]) }));
    expect(await screen.findByText("POST /api/v1/backups")).toBeTruthy();
    expect(screen.getByText(en["api.outcomeNotPermitted"])).toBeTruthy();
  });

  it("opens a token's log in a window of its own", async () => {
    await renderCard(payload({ tokens: [token({ lastUsedAt: 1_700_000_100 })] }));
    getApiTokenActivity.mockResolvedValue({ ok: true, runs: [], events: [] });
    fireEvent.click(await screen.findByRole("button", { name: new RegExp(en["mcp.log"]) }));
    const log = await screen.findByRole("dialog", { name: "Uptime Kuma" });
    expect(within(log).getByRole("button", { name: en["common.done"] })).toBeTruthy();
  });

  it("lists the revoked tokens without a fold", async () => {
    await renderCard(payload({ revoked: [token({ id: "t2", label: "Old script", revokedAt: 1_700_000_200 })] }));
    expect(await screen.findByText("Old script")).toBeTruthy();
    expect(document.querySelector("[aria-expanded]")).toBeNull();
  });

  it("revokes a token only on the second press and says it stops for good", async () => {
    await renderCard(payload({ tokens: [token()] }));
    revokeApiToken.mockResolvedValue({ ok: true });
    fireEvent.click(await screen.findByRole("button", { name: en["mcp.revoke"] }));
    expect(revokeApiToken).not.toHaveBeenCalled();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByText(en["mcp.revokeWarn"].replace("{name}", "Uptime Kuma"))).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: en["api.revokeAsk"] }));
    await waitFor(() => expect(revokeApiToken).toHaveBeenCalledTimes(1));
    expect(revokeApiToken).toHaveBeenCalledWith("t1");
  });

  it("replaces a token only on the second press and says the old one stops", async () => {
    await renderCard(payload({ tokens: [token()] }));
    rotateApiToken.mockResolvedValue({ ok: true, key: "bvapi_new", item: token({ hint: "n3w1" }) });
    fireEvent.click(await screen.findByRole("button", { name: en["api.rotate"] }));
    expect(rotateApiToken).not.toHaveBeenCalled();
    expect(screen.getByText(en["api.rotateWarn"].replace("{name}", "Uptime Kuma"))).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: en["api.rotateAsk"] }));
    await waitFor(() => expect(rotateApiToken).toHaveBeenCalledWith("t1"));
  });

  it("deletes a revoked token only on the second press", async () => {
    await renderCard(payload({ revoked: [token({ id: "t2", label: "Old script", revokedAt: 1_700_000_200 })] }));
    purgeApiToken.mockResolvedValue({ ok: true });
    fireEvent.click(await screen.findByRole("button", { name: en["common.delete"] }));
    expect(purgeApiToken).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: en["confirmButton.delete"] }));
    await waitFor(() => expect(purgeApiToken).toHaveBeenCalledTimes(1));
    expect(purgeApiToken).toHaveBeenCalledWith("t2");
  });
});
