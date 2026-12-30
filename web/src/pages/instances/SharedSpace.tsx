import type { SharedSpace as Space } from "../../lib/api";
import { humanBytes } from "../../lib/forecast";
import type { useT } from "../../lib/i18n";

type T = ReturnType<typeof useT>["t"];

/** How strongly each server's part of the upper bar is coloured, in turn. */
const SHADES = [85, 40, 62, 25];
const shade = (i: number) => `color-mix(in srgb, var(--accent) ${SHADES[i % SHADES.length]}%, var(--stone-surface3))`;

/** SharedSpace draws what a shared repository saves: above, what each server
 *  would need for itself, end to end, and below what they take together, with
 *  the room it leaves free. */
export function SharedSpace({ t, space }: { t: T; space?: Space }) {
  if (!space) return <p className="text-xs text-stone-textMuted">{t("sharedUpkeep.notMeasured")}</p>;
  const apart = space.hosts.reduce((sum, h) => sum + h.bytes, 0);
  const width = (bytes: number) => `${Math.min(100, (bytes / Math.max(apart, 1)) * 100)}%`;
  return (
    <figure className="flex flex-col gap-3">
      <div aria-hidden="true" className="flex flex-col gap-1.5">
        <div className="flex h-5 gap-0.5 overflow-hidden rounded-control">
          {space.hosts.map((h, i) => (
            <span key={h.host} style={{ width: width(h.bytes), backgroundColor: shade(i) }} />
          ))}
        </div>
        <div className="glim-space-free h-8 overflow-hidden rounded-control">
          <span className="block h-full rounded-control bg-accent" style={{ width: width(space.total) }} />
        </div>
      </div>
      <figcaption className="flex flex-col gap-1.5">
        <p className="text-sm text-stone-text">
          {t("sharedUpkeep.space")
            .replace("{used}", () => humanBytes(space.total))
            .replace("{servers}", () => t("sharedUpkeep.servers", space.hosts.length))
            .replace("{apart}", () => humanBytes(apart))
            .replace("{saved}", () => humanBytes(Math.max(apart - space.total, 0)))}
        </p>
        <ul className="flex flex-wrap gap-x-5 gap-y-1 text-xs text-stone-textSub">
          {space.hosts.map((h, i) => (
            <li key={h.host} className="flex items-center gap-1.5">
              <span aria-hidden="true" className="h-2.5 w-2.5 flex-none rounded-[3px]" style={{ backgroundColor: shade(i) }} />
              <span>
                {t("sharedUpkeep.usedBy")
                  .replace("{name}", () => h.name || h.host)
                  .replace("{size}", () => humanBytes(h.bytes))}
              </span>
            </li>
          ))}
        </ul>
      </figcaption>
    </figure>
  );
}
