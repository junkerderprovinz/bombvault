// The small pieces the pairing cards share.
import type { ReactNode } from "react";
import { instanceKindOf } from "@glimstone/core";
import { Badge } from "@glimstone/react/Badge";
import { ConnectionRow } from "@glimstone/react/ConnectionRow";
import { KindGlyph } from "@glimstone/react/KindGlyph";
import { withinBase } from "../../../lib/base";
import { useT } from "../../../lib/i18n";
import { ABOUT_KINDS } from "../../instances/about";
import { clock } from "./pairStage";

/** A stack of instance bars. */
export function Rows({ children }: { children: ReactNode }) {
  return <ul className="flex min-w-0 flex-col gap-3">{children}</ul>;
}

const NO_STOCK = { test: "", edit: "", remove: "" };

/**
 * One instance of the group as a bar: the glyph of where it runs on its tile,
 * the name with its route or the mark of this instance, its kind and anything
 * amiss under that, and its buttons at the end. Being in the list already says
 * it is paired. An instance that names no kind keeps the app's logo.
 */
export function InstanceBar({
  name,
  kind,
  badges,
  state,
  note,
  children,
}: {
  name: string;
  /** "android" for a phone, or the word an instance reports for where it runs. */
  kind?: string;
  badges?: ReactNode;
  state?: ReactNode;
  note?: string;
  /** The buttons at the end. */
  children?: ReactNode;
}) {
  const { t } = useT();
  const glyph = instanceKindOf(kind);
  const word = kind === "android" ? "fleet.kindAndroid" : ABOUT_KINDS[kind ?? ""];
  return (
    <li data-instance-row>
      <ConnectionRow
        name={name}
        title={name}
        mark={glyph ? <KindGlyph kind={glyph} size={32} /> : <img src={withinBase("/logo.svg")} alt="" draggable={false} className="object-contain" />}
        badges={badges}
        text={NO_STOCK}
      >
        <div className="glim-connection-foot">
          <div className="glim-connection-about">
            {(word || state) && (
              <div className="glim-connection-badges justify-start!">
                {word && <Badge>{t(word)}</Badge>}
                {state}
              </div>
            )}
            {note && <p className="glim-connection-status text-meta text-stone-textMuted">{note}</p>}
          </div>
          {children && <span className="glim-connection-actions">{children}</span>}
        </div>
      </ConnectionRow>
    </li>
  );
}

/** A line under the group that says it is still waiting, with three breathing dots. */
export function WaitRow({ text, seconds }: { text: string; seconds?: number }) {
  return (
    <div data-testid="wait-row" className="flex items-center gap-3 border-t border-stone-border/60 pt-3 text-stone-textSub">
      <span className="flex shrink-0 gap-1" aria-hidden="true">
        {[0, 1, 2].map((i) => (
          <span key={i} className="glim-wait-dot h-1.5 w-1.5 rounded-full bg-accentText" style={{ animationDelay: `${i * 200}ms` }} />
        ))}
      </span>
      <span className="text-sm">{text}</span>
      {seconds !== undefined && <span className="ms-auto text-xs tabular-nums text-stone-textMuted">{clock(seconds)}</span>}
    </div>
  );
}
