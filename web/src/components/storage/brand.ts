import type { CSSProperties } from "react";
import type { TileMark } from "@glimstone/core";
import type { StorageLocation } from "../../lib/api";
import { storageEntry } from "../destinations/providers";

/** The brand a storage location's provider is drawn in, where its logo has one. */
export function brandOf(location: Pick<StorageLocation, "provider">): TileMark | undefined {
  return storageEntry(location.provider)?.mark;
}

/** The colours a picture paints a provider's body in, as the tiles of its
 *  logo do elsewhere: the brand for the body and its ink for the mark on it. */
export function brandStyle(brand: TileMark | undefined): CSSProperties | undefined {
  if (!brand) return undefined;
  return { "--brand": brand.tile, "--mark-ink": brand.ink, "--mark-cut": "transparent", color: brand.ink } as CSSProperties;
}
