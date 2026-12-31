// The settings search bar stands above the first card once somebody scrolls up
// at the top of the page or calls it, and changing settings page puts it away
// again. A scroll up further down is somebody reading back.
//
// At the top the browser fires no scroll event, so the push past it is read
// from the wheel and from a finger. Chromium scrolls the page before its wheel
// event arrives, so only a page that already rests at the top counts.
import { useCallback, useEffect, useRef, useState } from "react";

/** How much movement counts as a direction rather than as settling noise. */
const DELTA = 6;

/** How long the page has to have been at its top. */
const REST_MS = 250;

/**
 * @param resetKey  changes with the settings page; the bar goes away.
 * @param pinned    true while the bar is in use, so typing in it cannot make
 *                  it vanish under the hand using it.
 */
export function useRevealOnScrollUp(resetKey: string, pinned: boolean) {
  const [revealed, setRevealed] = useState(false);
  /** Since when the page is at its top, null further down. */
  const topSince = useRef<number | null>(null);

  useEffect(() => {
    setRevealed(false);
    topSince.current = performance.now();
  }, [resetKey]);

  useEffect(() => {
    const main = document.getElementById("bv-main");
    if (!main) return;
    let lastTop = main.scrollTop;
    let pulledFrom: number | null = null;
    if (lastTop > 0) topSince.current = null;

    const rests = () => topSince.current !== null && performance.now() - topSince.current >= REST_MS;
    const hide = () => {
      if (!pinned) setRevealed(false);
    };
    const onWheel = (e: WheelEvent) => {
      if (e.deltaY < -DELTA && rests()) setRevealed(true);
      else if (e.deltaY > DELTA) hide();
    };
    const onScroll = () => {
      const down = main.scrollTop - lastTop;
      lastTop = main.scrollTop;
      if (lastTop > 0) topSince.current = null;
      else topSince.current ??= performance.now();
      if (down >= DELTA) hide();
    };
    const onTouchStart = (e: TouchEvent) => {
      pulledFrom = rests() ? e.touches[0].clientY : null;
    };
    const onTouchMove = (e: TouchEvent) => {
      if (pulledFrom !== null && e.touches[0].clientY - pulledFrom > DELTA) setRevealed(true);
    };

    main.addEventListener("wheel", onWheel, { passive: true });
    main.addEventListener("scroll", onScroll, { passive: true });
    main.addEventListener("touchstart", onTouchStart, { passive: true });
    main.addEventListener("touchmove", onTouchMove, { passive: true });
    return () => {
      main.removeEventListener("wheel", onWheel);
      main.removeEventListener("scroll", onScroll);
      main.removeEventListener("touchstart", onTouchStart);
      main.removeEventListener("touchmove", onTouchMove);
    };
  }, [pinned, resetKey]);

  return {
    revealed,
    show: useCallback(() => setRevealed(true), []),
    hide: useCallback(() => setRevealed(false), []),
  };
}
