import type { CSSProperties, ReactNode } from "react";
import { connectionTile, type TileMark } from "@glimstone/core";
import { BrandMark } from "@glimstone/react/ReadmeButton";

/** ServiceLogo is a service's mark across the head of the window that asks
 *  about it, on the colour its tile has. A glyph of our own stands on the
 *  accent. */
export function ServiceLogo({ mark }: { mark: TileMark | ReactNode }) {
  const { svg, wordmark, style } = connectionTile(mark);
  return (
    <span className={`glim-window-logo${wordmark ? " glim-window-logo--wordmark" : ""}`} style={style as CSSProperties}>
      {svg ? <BrandMark svg={svg} /> : (mark as ReactNode)}
    </span>
  );
}
