// Mirrors GlimStone's EmptyState until the package carries it: it takes a house picture by name.
import { EMPTY_ART, type EmptyArtName } from "./emptyArt";
import type { ReactNode } from "react";

/**
 * What a list, table or panel shows when it holds nothing: a glyph or a house picture and a
 * title in the muted ink, an optional hint and an optional action. "Nothing
 * here yet" and "nothing matches the filter" take the same shape with different
 * words, so somebody is not sent looking for a filter that was never set.
 */
export function EmptyState({
  glyph,
  art,
  title,
  hint,
  action,
  nested = false,
}: {
  /** The page's own glyph, so the empty state echoes the place it is on. */
  glyph?: ReactNode;
  /** House picture of the empty state, shown in place of the glyph where the card has room for it. */
  art?: EmptyArtName;
  /** What is missing, such as "No backups yet" or "No backups match the filter". */
  title: string;
  /** One line on how to get there; anything longer goes into a bubble or a window. */
  hint?: string;
  /** A Button that gets out of the empty state, such as "Add a backup" or "Clear the filter". */
  action?: ReactNode;
  /** It stands inside a card, which already provides the surface. */
  nested?: boolean;
}) {
  return (
    <div data-glim="EmptyState" data-glim-title={title} className={nested ? "glim-empty" : "glim-card glim-empty"}>
      {art ? (
        <span className="glim-empty-art" aria-hidden="true" dangerouslySetInnerHTML={{ __html: EMPTY_ART[art] }} />
      ) : (
        glyph && (
          <span className="glim-empty-glyph" aria-hidden="true">
            {glyph}
          </span>
        )
      )}
      <p className="glim-empty-title">{title}</p>
      {hint && <p className="glim-empty-hint">{hint}</p>}
      {action}
    </div>
  );
}
