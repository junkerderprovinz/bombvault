import { pickSub, pickSurface, pickWithArrows } from "../entry/Choice";
import type { RestoreWhere } from "../../lib/restorePlan";
import { TargetScene } from "./TargetScene";

/** WhereOption is one target of a restore, with the scene that plays it. Its
 *  radio group is one tab stop, and the arrow keys pick the next target, as
 *  in any radio group. */
export function WhereOption({
  where,
  on,
  title,
  sub,
  kept,
  disabled,
  onPick,
}: {
  where: RestoreWhere;
  on: boolean;
  title: string;
  sub: string;
  kept: boolean;
  disabled: boolean;
  onPick: () => void;
}) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={on}
      tabIndex={on ? 0 : -1}
      disabled={disabled}
      onClick={onPick}
      onKeyDown={pickWithArrows}
      className={`flex items-center gap-3 rounded-control p-3 text-start transition-colors ${pickSurface(on)}`}
    >
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="text-sm font-semibold wrap-anywhere">{title}</span>
        <span className={`text-xs wrap-anywhere ${pickSub(on)}`}>{sub}</span>
      </span>
      <TargetScene where={where} playing={on} kept={kept} />
    </button>
  );
}
