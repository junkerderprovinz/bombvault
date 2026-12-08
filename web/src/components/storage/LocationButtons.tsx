import type { StorageLocation } from "../../lib/api";
import { Button } from "../Button";
import { LocationMark } from "./LocationMark";

export interface LocationButton {
  id: string;
  label: string;
  /** What the button's mark is drawn from: the provider's logo in its own
   *  colours, or the glyph of a folder or an address. */
  mark: Pick<StorageLocation, "provider" | "kind">;
  disabled?: boolean;
  title?: string;
}

/**
 * LocationButtons are the storage locations a backup can go to, side by side
 * as plain buttons, each with its provider's logo or its glyph. A lit button
 * is a place the backup goes to.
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
    <div role="group" aria-label={label} data-location-buttons className="flex flex-wrap gap-2">
      {items.map((item) => {
        const on = active.has(item.id);
        return (
          <Button
            key={item.id}
            label={item.label}
            labelKey={null}
            keepLabel
            glyph={<LocationMark location={item.mark} size="glyph" bare />}
            tone={on ? "accent" : "neutral"}
            pressed={on}
            disabled={disabled || item.disabled}
            title={item.title}
            onClick={() => onPress(item.id)}
          />
        );
      })}
    </div>
  );
}
