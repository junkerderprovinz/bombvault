/** Loads the stylesheet olderCss.ts wrote for a browser that would drop most of the current one. */
export function takeOlderStyles() {
  if (CSS.supports("color", "color-mix(in oklab, red, red)")) return;
  for (const link of document.querySelectorAll<HTMLLinkElement>('link[rel="stylesheet"]')) {
    link.href = link.href.replace(/\.css$/, ".older.css");
  }
}
