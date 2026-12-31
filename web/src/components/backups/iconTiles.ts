import type { TileMark } from "@glimstone/core";
import { useEffect, useReducer } from "react";
import { inkIcon } from "../../lib/iconInk";
import { programIconUrl } from "./kinds";

// The picker shows an icon 40 pixels wide, and a sharp screen has three dots to
// each of them.
const SIDE = 128;

// What was worked out, for as long as the page is open. An icon that cannot be
// read stands here without a mark.
const marks = new Map<string, TileMark | undefined>();

/** useIconTiles gives programs whose logo comes from their own icon a tile in
 *  that icon's colour. A program is missing until its icon is worked out. */
export function useIconTiles(ids: string[]): ReadonlyMap<string, TileMark | undefined> {
  const [, show] = useReducer((n: number) => n + 1, 0);
  const wanted = ids.join("\n");

  useEffect(() => {
    let open = true;
    void (async () => {
      for (const id of wanted.split("\n").filter((id) => id && !marks.has(id))) {
        const mark = await tileMark(id).catch(() => undefined);
        marks.set(id, mark);
        if (!open) return;
        if (mark) show();
      }
    })();
    return () => {
      open = false;
    };
  }, [wanted]);

  return marks;
}

const picture = (src: string) => `<img src="${src}" alt="" class="size-full object-contain">`;

async function tileMark(id: string): Promise<TileMark | undefined> {
  const src = programIconUrl(id);
  const res = await fetch(src);
  if (!res.ok) return undefined;
  const img = new Image();
  img.src = await drawable(await res.blob());
  await img.decode();

  const scale = SIDE / Math.max(img.naturalWidth, img.naturalHeight);
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(img.naturalWidth * scale));
  canvas.height = Math.max(1, Math.round(img.naturalHeight * scale));
  const g = canvas.getContext("2d", { willReadFrequently: true });
  if (!g) return undefined;
  g.drawImage(img, 0, 0, canvas.width, canvas.height);
  const icon = inkIcon(g.getImageData(0, 0, canvas.width, canvas.height).data, canvas.width);
  if (!icon) return undefined;
  g.putImageData(new ImageData(icon.pixels, canvas.width, canvas.height), 0, 0);
  return { svg: picture(src), hover: picture(canvas.toDataURL()), tile: icon.tile, ink: icon.ink };
}

/** The icon as an address a canvas can draw. Firefox squeezes an SVG that names
 *  no size of its own, so it gets the one of its viewBox. */
async function drawable(icon: Blob): Promise<string> {
  if (icon.type !== "image/svg+xml") return dataUrl(icon);
  const svg = new DOMParser().parseFromString(await icon.text(), "image/svg+xml");
  const [, , width, height] = (svg.documentElement.getAttribute("viewBox") ?? "").trim().split(/[\s,]+/);
  if (width && height) {
    svg.documentElement.setAttribute("width", width);
    svg.documentElement.setAttribute("height", height);
  }
  return `data:image/svg+xml,${encodeURIComponent(new XMLSerializer().serializeToString(svg))}`;
}

function dataUrl(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result as string);
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(blob);
  });
}
