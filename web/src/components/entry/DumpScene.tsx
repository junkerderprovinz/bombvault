import type { ReactNode } from "react";
import { useT } from "../../lib/i18n";
import { IconPause } from "../glyphs";
import { ART, Kit, Part } from "../art";
import { InfoBubble } from "../InfoBubble";

function Chip({ className = "", children }: { className?: string; children: ReactNode }) {
  return (
    <foreignObject x="0" y="14" width="100" height="24" className={className}>
      <div className="flex h-full items-center justify-center">
        <span className="inline-flex items-center gap-1.5 rounded-pill bg-stone-surface3 px-2 py-0.5 text-[10px] leading-tight text-stone-text">
          {children}
        </span>
      </div>
    </foreignObject>
  );
}

function Caption({ className = "", children }: { className?: string; children: ReactNode }) {
  return (
    <foreignObject x="0" y="148" width="304" height="24" className={className}>
      <p className="flex h-full items-center justify-center text-center text-[11px] leading-tight text-stone-textSub">
        {children}
      </p>
    </foreignObject>
  );
}

/** A place in the repository, which shows its field only once the backup has
 *  put its restore point there, clear of the edge of the well. */
function Slot({ y, lit, className = "", children }: { y: number; lit: boolean; className?: string; children?: ReactNode }) {
  if (!lit) return null;
  return (
    <g className={className}>
      <rect x="197" y={y - 13} width="90" height="26" rx="7" className="fill-stone-surface3" />
      {children}
    </g>
  );
}

function SlotLabel({ y, mono = false, children }: { y: number; mono?: boolean; children: ReactNode }) {
  return (
    <foreignObject x="216" y={y - 9} width="70" height="18">
      <div className={`flex h-full items-center truncate text-[10px] leading-none text-stone-text ${mono ? "font-mono" : ""}`}>
        {children}
      </div>
    </foreignObject>
  );
}

/**
 * DumpScene shows one backup of a container that is a database: the dump
 * leaves the running database as a file, the container's files follow, and
 * both lie in the repository as two restore points. Its markup is the last
 * frame, and the stylesheet plays the way there as a loop. Without the dump
 * the picture stands still and shows the one restore point that is left.
 */
export function DumpScene({
  on,
  stops,
  file,
}: {
  on: boolean;
  /** The container is stopped while its files are read. */
  stops: boolean;
  /** The dump's file name on the picture. */
  file: string;
}) {
  const { t } = useT();
  const play = (name: string) => (on ? name : "");

  return (
    <figure className="glim-pic glim-dump m-0 flex min-w-0 flex-col gap-1 rounded-card bg-stone-surface2 px-3.5 pb-3 pt-2.5">
      <figcaption className="flex items-center gap-1.5 text-sm font-semibold text-stone-text">
        {t("entry.dump.title")}
        <InfoBubble tip={t("entry.dump.hint")} />
      </figcaption>
      <svg
        viewBox="0 0 304 172"
        role="img"
        aria-label={t(on ? "entry.dump.label" : "entry.dump.labelWithout")}
        className={`mx-auto block w-full max-w-[460px] overflow-visible ${ART}`}
      >
        <Part name="repository">
          <foreignObject x="184" y="14" width="116" height="16">
            <div className="flex h-full items-center justify-end text-[9px] leading-none text-stone-textSub">
              {t("entry.settings.repository")}
            </div>
          </foreignObject>
        </Part>
        <Part name="ways" layer={1}>
          <path
            d="M100 58H182"
            strokeWidth="2"
            strokeLinecap="round"
            strokeDasharray="2 7"
            className={`fill-none ${on ? "stroke-stone-textMuted/60" : "stroke-stone-textMuted/25"}`}
          />
          <path
            d="M88 110H182"
            strokeWidth="2"
            strokeLinecap="round"
            strokeDasharray="2 7"
            className="fill-none stroke-stone-textMuted/60"
          />
        </Part>
        <Part name="container" layer={2}>
          <Kit name="containerend" x={56} y={88} width={64} />
        </Part>

        <Part name="state" layer={4}>
          <Chip className={stops ? play("glim-dump-running") : ""}>
            <i aria-hidden="true" className="h-[7px] w-[7px] flex-none rounded-full bg-statusOkSolid" />
            {t("entry.dump.running")}
          </Chip>
          {on && stops && (
            <Chip className="glim-dump-paused opacity-0">
              <span aria-hidden="true" className="flex text-stone-textSub [&_svg]:h-2 [&_svg]:w-2">
                <IconPause />
              </span>
              {t("entry.dump.paused")}
            </Chip>
          )}
        </Part>

        <Part name="restore-points" layer={3}>
          <Slot y={58} lit={on} className="glim-dump-settle">
            <Kit name="sheet" x={206} y={58} width={13} />
            <SlotLabel y={58} mono>
              {file}
            </SlotLabel>
          </Slot>
          {!on && (
            <foreignObject x="197" y="49" width="90" height="18">
              <div className="flex h-full items-center justify-center text-[10px] leading-none text-stone-textMuted">
                {t("entry.dump.none")}
              </div>
            </foreignObject>
          )}
          <Slot y={110} lit className={play("glim-dump-settle")}>
            <Kit name="folder" x={206} y={110} width={15} />
            <SlotLabel y={110}>{t("entry.dump.backup")}</SlotLabel>
          </Slot>
        </Part>

        <Part name="database" layer={4}>
          <g transform="translate(84 58)">
            {on && <circle r="13" strokeWidth="2" className="glim-dump-ring fill-none stroke-(--pic) opacity-0" />}
            <g className="glim-art-pop">
              <g className={play("glim-dump-badge")} opacity={on ? undefined : 0.45}>
                <Kit name="cylinder" x={0} y={0} width={22} />
              </g>
            </g>
          </g>
        </Part>

        {on && (
          <Part name="moving" layer={5}>
            <g transform="translate(202 110)">
              <g className="glim-dump-pack opacity-0">
                <Kit name="folder" x={0} y={0} width={20} />
              </g>
            </g>
            <g transform="translate(206 58)">
              <g className="glim-dump-sheet opacity-0">
                <g className="glim-dump-sheet-grow">
                <Kit name="sheet" x={0} y={0} width={13} />
              </g>
              </g>
            </g>
            <text
              x="142"
              y="88"
              textAnchor="middle"
              fontSize="9.5"
              className="glim-dump-name fill-stone-text font-mono opacity-0"
            >
              {file}
            </text>
            <Caption className="glim-dump-say-dump opacity-0">{t("entry.dump.fromRunning")}</Caption>
            <Caption className="glim-dump-say-files opacity-0">{t("entry.dump.thenFiles")}</Caption>
          </Part>
        )}
        <Part name="caption" layer={1}>
          <Caption className={play("glim-dump-settle")}>{t(on ? "entry.dump.twoPoints" : "entry.dump.without")}</Caption>
        </Part>
      </svg>
    </figure>
  );
}
