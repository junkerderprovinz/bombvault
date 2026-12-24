import { useRef, useState, type ReactNode } from "react";
import { EmptyState } from "@glimstone/react/EmptyState";
import { useT } from "../lib/i18n";
import { CardFoot } from "../pages/settings/shared";
import { ActionMenu } from "./backups/ActionMenu";
import { Button } from "./Button";
import { IconAdd, IconTrash } from "./navGlyphs";

export interface ExceptionSection {
  id: string;
  label: string;
  glyph: ReactNode;
}

/**
 * Exceptions lists only the sections that differ from a shared rule, each
 * with its own value. A section joins the list through the Exception button
 * and leaves it through its bin, which gives it back to the rule. What the
 * rule is stands in the (i) of whatever holds the list.
 */
export function Exceptions({
  label,
  taken,
  free,
  emptyTitle,
  emptyGlyph,
  control,
  onAdd,
  onRemove,
  disabled,
}: {
  /** What the list sets, as the name of the list of sections to add. */
  label: string;
  /** The sections with a value of their own, in the order they show. */
  taken: ExceptionSection[];
  /** The sections that follow the rule and can still be added. */
  free: ExceptionSection[];
  /** What shows while every section follows the rule. */
  emptyTitle: string;
  /** The picture over it, for a list with a card of its own. */
  emptyGlyph?: ReactNode;
  control: (id: string) => ReactNode;
  onAdd: (id: string) => void;
  onRemove: (id: string) => void;
  disabled?: boolean;
}) {
  const { t } = useT();
  // The button the menu opened from, while it is open.
  const [menuAt, setMenuAt] = useState<HTMLElement | null>(null);
  const addRef = useRef<HTMLButtonElement>(null);

  return (
    <div className="flex flex-col gap-4">
      {taken.length === 0 && <EmptyState nested glyph={emptyGlyph} title={emptyTitle} />}
      {taken.length > 0 && (
        <div className="flex flex-col divide-y divide-stone-border/60">
          {taken.map((section) => (
            <div
              key={section.id}
              data-exception={section.id}
              className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3 first:pt-0 last:pb-0"
            >
              <span className="min-w-0 text-sm text-stone-text wrap-break-word">{section.label}</span>
              <div className="ms-auto flex min-w-0 max-w-full flex-wrap items-center justify-end gap-2">
                {control(section.id)}
                <Button
                  label={`${t("exceptions.remove")}: ${section.label}`}
                  labelKey="exceptions.remove"
                  glyph={<IconTrash />}
                  variant="icon"
                  glyphOnly
                  disabled={disabled}
                  onClick={() => onRemove(section.id)}
                />
              </div>
            </div>
          ))}
        </div>
      )}
      {free.length > 0 && (
        <CardFoot>
          <Button
            ref={addRef}
            label={t("exceptions.add")}
            labelKey="exceptions.add"
            glyph={<IconAdd />}
            disabled={disabled}
            ariaExpanded={menuAt !== null}
            onClick={() => setMenuAt((at) => (at ? null : addRef.current))}
          />
        </CardFoot>
      )}
      {menuAt && (
        <ActionMenu
          label={label}
          place={{ anchor: menuAt }}
          onClose={() => setMenuAt(null)}
          actions={free.map((section) => ({
            id: section.id,
            label: section.label,
            glyph: section.glyph,
            onSelect: () => onAdd(section.id),
          }))}
        />
      )}
    </div>
  );
}
