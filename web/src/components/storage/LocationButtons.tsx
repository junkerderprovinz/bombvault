import type { CSSProperties, ReactNode } from "react";
import { isTileMark, pickMarkClass, pickTileStyle, type TileMark } from "@glimstone/core";
import { BrandMark, ReadmeButton } from "@glimstone/react/ReadmeButton";
import type { StorageLocation } from "../../lib/api";
import { storageEntry, storageGlyph } from "../destinations/providers";
import { IconCloud, IconLocal } from "../navGlyphs";

export interface LocationButton {
  id: string;
  label: string;
  /** What the button's mark is drawn from: the provider's logo, or the glyph
   *  of a folder or an address. */
  mark: Pick<StorageLocation, "provider" | "kind">;
  disabled?: boolean;
  title?: string;
}

function markOf({ provider, kind }: LocationButton["mark"]): TileMark | ReactNode {
  const entry = storageEntry(provider);
  if (entry?.mark) return entry.mark;
  if (provider) return storageGlyph(entry?.glyph);
  return kind === "local" ? <IconLocal /> : <IconCloud />;
}

/**
 * LocationButtons are the storage locations a backup can go to, side by side
 * in the form of GlimStone's README buttons: the logo, then the name. A button
 * fills with its provider's colour under the pointer and stays filled while
 * the backup goes there; one of our own glyphs takes the accent.
 */
export function LocationButtons({
  label,
  items,
  active,
  disabled = false,
  onPress,
}: {
  label: string;
  items: LocationButton[];
  active: ReadonlySet<string>;
  disabled?: boolean;
  onPress: (id: string) => void;
}) {
  return (
    <div role="group" aria-label={label} data-location-buttons className="glim-readme-btn-rows glim-location-pick">
      {items.map((item) => {
        const mark = markOf(item.mark);
        const off = disabled || item.disabled;
        return (
          <div key={item.id} data-location={item.id} style={pickTileStyle(mark) as CSSProperties | undefined}>
            <ReadmeButton
              brand="house"
              parts={[{ name: item.label, onClick: off ? undefined : () => onPress(item.id) }]}
              soonLabel={item.title ?? ""}
              current={active.has(item.id)}
              mark={isTileMark(mark) ? <BrandMark svg={mark.svg} hover={mark.hover} /> : mark}
              markClass={pickMarkClass(mark)}
              tip={off ? undefined : item.title}
            />
          </div>
        );
      })}
    </div>
  );
}
