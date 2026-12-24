// Where the back button of a phone's page head leads. The bar's own pages have
// none. Settings goes back to the page its gear was pressed on, and a page that
// opens from Settings or from a card of a main page goes back there.
import { useEffect } from "react";
import { useLocation } from "react-router-dom";
import { barDestinations } from "./navModel";
import { useNavHost } from "./usePlatform";

// Kept until the page reloads, which leaves the defaults.
let lastMain: string | null = null;
let lastAbove: string | null = null;

/** usePageAbove is the address of the page above this one, null on a page of the bar. */
export function usePageAbove(): string | null {
  const { pathname, search } = useLocation();
  const bar = barDestinations(useNavHost());
  // The welcome page stands in for the overview.
  const main = pathname === "/welcome" || bar.some((d) => d.to === pathname);
  const settings = pathname === "/settings" || pathname.startsWith("/settings/");
  useEffect(() => {
    if (main) lastMain = pathname + search;
    if (main || settings) lastAbove = pathname + search;
  }, [main, settings, pathname, search]);
  if (main) return null;
  return settings ? (lastMain ?? bar[0].to) : (lastAbove ?? "/settings");
}
