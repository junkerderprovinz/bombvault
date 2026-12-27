// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import type { ItemRef } from "../../lib/api";
import { formatTs } from "../../lib/reltime";
import { removalPreview, renderWithProviders } from "../../lib/placement.testsupport";

const fake = await vi.hoisted(async () =>
  (await import("../../lib/placement.testsupport")).createPlacementApi()
);

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  ...fake.api,
}));

const { OffsiteRemovalDialog } = await import("./OffsiteRemovalDialog");

const item: ItemRef = { domain: "containers", key: "vaultwarden" };

function open(shown?: { item: ItemRef; name: string }) {
  const onDone = vi.fn();
  const onClose = vi.fn();
  renderWithProviders(
    <OffsiteRemovalDialog
      item={shown?.item ?? item}
      name={shown?.name ?? "vaultwarden"}
      target={{ id: "t-b2", name: "B2" }}
      onDone={onDone}
      onClose={onClose}
    />
  );
  return { onDone, onClose };
}

function at(time: string): string {
  return formatTs(Date.parse(time) / 1000);
}

describe("OffsiteRemovalDialog", () => {
  beforeEach(() => fake.reset());
  afterEach(cleanup);

  it("makes the delete the one accent and leaves Cancel neutral", async () => {
    open();
    const del = await screen.findByRole("button", { name: "Delete in B2" });
    expect(del.className).toContain("bg-accent");
    expect(screen.getByRole("button", { name: "Cancel" }).className).not.toContain("bg-accent");
  });

  it("asks with the count when nothing exists only at the target", async () => {
    const { onDone } = open();
    expect(await screen.findByRole("dialog", { name: "Delete every copy of vaultwarden in B2?", description: "Copies: 14." })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Delete in B2" }));
    expect(fake.callsTo("deleteAtTarget")).toEqual([]);
    fireEvent.click(screen.getByRole("button", { name: "Really delete?" }));
    await waitFor(() => expect(onDone).toHaveBeenCalledWith(14));
    expect(fake.callsTo("deleteAtTarget")).toEqual([[item, "t-b2", [], ""]]);
  });

  it("lists the snapshots found only there", async () => {
    fake.reply("getOffsiteRemoval", {
      ok: true,
      ...removalPreview({ onlyThere: [{ id: "b9aa", time: "2026-09-01T03:00:00Z" }] }),
    });
    const { onDone } = open();
    const button = (await screen.findByRole("button", { name: "Delete in B2" })) as HTMLButtonElement;
    expect(screen.getByText(at("2026-09-01T03:00:00Z"))).toBeTruthy();
    expect(screen.queryByRole("textbox")).toBeNull();
    fireEvent.click(button);
    expect(fake.callsTo("deleteAtTarget")).toEqual([]);
    fireEvent.click(screen.getByRole("button", { name: "Really delete?" }));
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    expect(fake.callsTo("deleteAtTarget")).toEqual([[item, "t-b2", ["b9aa"], "vaultwarden"]]);
  });

  it("sends the name the server compares, not the one on the card", async () => {
    const vm: ItemRef = { domain: "vms", key: "win10-gaming" };
    fake.reply("getOffsiteRemoval", {
      ok: true,
      ...removalPreview({ name: "win10-gaming", onlyThere: [{ id: "b9aa", time: "2026-09-01T03:00:00Z" }] }),
    });
    const { onDone } = open({ item: vm, name: "Windows 10" });
    expect(await screen.findByRole("dialog", { name: "Delete every copy of Windows 10 in B2?" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Delete in B2" }));
    fireEvent.click(screen.getByRole("button", { name: "Really delete?" }));
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    expect(fake.callsTo("deleteAtTarget")).toEqual([[vm, "t-b2", ["b9aa"], "win10-gaming"]]);
  });

  it("says when the home could not be checked", async () => {
    fake.reply("getOffsiteRemoval", {
      ok: true,
      ...removalPreview({ homeUnreadable: true, onlyThere: [{ id: "b1aa", time: "2026-09-01T03:00:00Z" }] }),
    });
    open();
    expect(await screen.findByText("Whether NAS Keller still has them could not be checked.")).toBeTruthy();
  });

  it("names a direct home without a name of its own after its target", async () => {
    fake.reply("getOffsiteRemoval", {
      ok: true,
      ...removalPreview({ homeUnreadable: true, homeLabel: "", homeDirectOf: "Primary", onlyThere: [{ id: "b1aa", time: "2026-09-01T03:00:00Z" }] }),
    });
    open();
    expect(await screen.findByText("Whether Primary · direct still has them could not be checked.")).toBeTruthy();
  });

  it("shows the grown list in the same window and asks again", async () => {
    const first = [{ id: "b9aa", time: "2026-09-01T03:00:00Z" }];
    const grown = [...first, { id: "c7bb", time: "2026-09-02T03:00:00Z" }];
    fake.reply("getOffsiteRemoval", { ok: true, ...removalPreview({ onlyThere: first }) });
    fake.reply(
      "deleteAtTarget",
      { ok: false, code: "removal-grown", error: "grown", preview: removalPreview({ count: 15, onlyThere: grown }) },
      { ok: true, deleted: 15 }
    );
    const { onDone } = open();
    fireEvent.click(await screen.findByRole("button", { name: "Delete in B2" }));
    fireEvent.click(screen.getByRole("button", { name: "Really delete?" }));
    expect(await screen.findByText(at("2026-09-02T03:00:00Z"))).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Delete in B2" }));
    fireEvent.click(screen.getByRole("button", { name: "Really delete?" }));
    await waitFor(() => expect(onDone).toHaveBeenCalledWith(15));
    expect(fake.callsTo("deleteAtTarget")[1]).toEqual([item, "t-b2", ["b9aa", "c7bb"], "vaultwarden"]);
  });

  it("closes with the translated refusal when the target is append-only", async () => {
    fake.reply("deleteAtTarget", { ok: false, code: "append-only", error: "server sentence" });
    const { onClose } = open();
    fireEvent.click(await screen.findByRole("button", { name: "Delete in B2" }));
    fireEvent.click(screen.getByRole("button", { name: "Really delete?" }));
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(await screen.findByText("The target is append-only. Nothing here may delete from it.")).toBeTruthy();
  });

  it("closes with the server's own words when it refuses the delete", async () => {
    fake.reply("deleteAtTarget", { ok: false, error: "B2 could not be reached" });
    const { onClose } = open();
    fireEvent.click(await screen.findByRole("button", { name: "Delete in B2" }));
    fireEvent.click(screen.getByRole("button", { name: "Really delete?" }));
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(await screen.findByText("B2 could not be reached")).toBeTruthy();
  });

  it("offers a paired phone the sign-in before it closes", async () => {
    fake.reply("deleteAtTarget", { ok: false, code: "own-login-needed", error: "sign in at this instance's web interface" });
    const { onClose, onDone } = open();
    fireEvent.click(await screen.findByRole("button", { name: "Delete in B2" }));
    fireEvent.click(screen.getByRole("button", { name: "Really delete?" }));
    expect(await screen.findByRole("button", { name: "Sign in here" })).toBeTruthy();
    expect(onClose).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(onDone).not.toHaveBeenCalled();
  });
});
