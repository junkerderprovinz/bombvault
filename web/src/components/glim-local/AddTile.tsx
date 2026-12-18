import { ART, Kit, Part, type KitName } from "../art";

// Stands in for GlimStone's add tile, a choice tile with a picture.

/** The kit piece each way of adding draws, and how wide it stands. */
const ART_OF = {
  local: { piece: "folder", width: 104 },
  cloud: { piece: "cloud", width: 116 },
  s3: { piece: "cylinder", width: 66 },
  server: { piece: "server", width: 72 },
  group: { piece: "computer", width: 92 },
  rclone: { piece: "sheet", width: 72 },
} satisfies Record<string, { piece: KitName; width: number }>;

export type AddArt = keyof typeof ART_OF;

/** AddTile is one way to add something, as a tile with a picture, a title and
 *  one line under it. */
export function AddTile({
  art,
  title,
  sub,
  onClick,
  newId,
  newWay,
}: {
  art: AddArt;
  title: string;
  sub: string;
  onClick: () => void;
  newId?: string;
  newWay?: string;
}) {
  const { piece, width } = ART_OF[art];
  return (
    <button
      type="button"
      data-new={newId}
      data-new-way={newWay}
      onClick={onClick}
      className="glim-choice grid-cols-1 content-start justify-items-start gap-4"
    >
      <span className="glim-choice-art">
        <svg viewBox="0 0 200 150" className={ART} aria-hidden="true">
          <Part name={piece} layer={1}>
            <Kit name={piece} x={100} y={75} width={width} />
          </Part>
        </svg>
      </span>
      <span>
        <span className="glim-choice-title">{title}</span>
        <span className="glim-choice-sub">{sub}</span>
      </span>
    </button>
  );
}
