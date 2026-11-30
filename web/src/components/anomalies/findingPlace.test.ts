import { describe, expect, it } from "vitest";
import type { AnomalyView, StorageLocation, StorageLocationSection } from "../../lib/api";
import { findingPlace, STORAGE_PATH } from "./findingPlace";

function disk(domain: string): AnomalyView {
  return { scopeKind: "volume", scopeId: "dev:801", domain } as AnomalyView;
}

function location(id: string, name: string, ...domains: StorageLocationSection["domain"][]): StorageLocation {
  return {
    id,
    name,
    backend: "local",
    sections: domains.map((domain) => ({ domain })),
  } as StorageLocation;
}

const locations = [
  location("path:local", "Local", "containers", "files"),
  location("repo:r1", "Second disk", "vms"),
];

describe("findingPlace", () => {
  it("leads a disk finding to the one location that holds its sections", () => {
    expect(findingPlace(disk("containers,files"), locations)).toEqual({
      path: "/storage/path%3Alocal",
      name: "Local",
    });
  });

  it("leads to the list when the finding names no section", () => {
    expect(findingPlace(disk(""), locations)).toEqual({ path: STORAGE_PATH });
  });
});
