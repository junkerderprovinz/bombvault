// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, screen } from "@testing-library/react";
import type { FileSetView } from "../../lib/api";
import type { Entry } from "../../lib/entry";
import { en } from "../../lib/i18n";
import { renderWithProviders } from "../../lib/placement.testsupport";
import { KindHead } from "./KindHead";

function folderSet(over: Partial<FileSetView>): Entry {
  const set = { id: "set1", name: "Videos", path: "videos", excludes: [], enabled: true, lastBackup: 0, pathExists: true, ...over };
  return { detail: { kind: "files", set } } as unknown as Entry;
}

describe("a folder set's head", () => {
  afterEach(cleanup);

  it("names the size above which the set skips files", () => {
    renderWithProviders(<KindHead entry={folderSet({ maxFileSize: 300 * 1024 ** 2 })} tab="backups" onChanged={() => {}} />);
    expect(screen.getByText(en["files.maxFileSizeSet"].replace("{size}", "300 MB"))).toBeTruthy();
  });

  it("says nothing about a size when the set has no limit", () => {
    renderWithProviders(<KindHead entry={folderSet({ excludes: ["*.tmp"], maxFileSize: 0 })} tab="backups" onChanged={() => {}} />);
    expect(screen.getByText(en["files.excludesCount"].replace("{n}", "1"))).toBeTruthy();
    expect(screen.queryByText(/300 MB|0 MB/)).toBeNull();
  });
});
