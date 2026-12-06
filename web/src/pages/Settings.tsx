import { useEffect, useRef, type CSSProperties } from "react";
import { componentText } from "@glimstone/core";
import { useLayout } from "@glimstone/react/engines";
import { SettingsNav } from "@glimstone/react/SettingsNav";
import { Navigate, useLocation, useNavigate, useParams } from "react-router-dom";
import { Button } from "../components/Button";
import { PageTitle } from "../components/PageTitle";
import { withinBase } from "../lib/base";
import { PAGE_SHELL_RESPONSIVE } from "../lib/pageShell";
import { useT } from "../lib/i18n";
import { useToast } from "../lib/toast";
import { SettingsSearch, awaitJumpTarget, jumpTarget, markHit, type SearchJump } from "./settings/SettingsSearch";
import {
  GROUP_TITLE,
  SETTINGS_PAGES,
  groupTiles,
  isSettingsPage,
  orderPages,
  shownPages,
  readLastPage,
  redirectFor,
  useSettingsOrder,
  writeLastPage,
  writeOrder,
  type SettingsPageId,
} from "./settings/settingsPages";
import { SettingsStoreContext, useSettingsStore } from "./settings/settingsStore";
import { PAGE_COMPONENTS } from "./settings/pages";
import { useDesktopApp } from "../lib/usePlatform";

/** How long a jump waits for a card that appears after the page, before it
 *  says the card is not on screen. */
const JUMP_WAIT_MS = 3000;

// bv-convention-exception: page-uses-page-shell: the tiles stand beside the
// page, or before it on a phone, and the page column carries
// PAGE_SHELL_RESPONSIVE.
export function SettingsPage() {
  const { t, lang } = useT();
  const { push } = useToast();
  const navigate = useNavigate();
  const store = useSettingsStore();
  const { settings, loadError, loadSettings } = store;

  const { page: param } = useParams();
  // Without a page Settings is the list of its pages, which a phone shows alone.
  const page: SettingsPageId | null = isSettingsPage(param) ? param : null;
  const location = useLocation();
  const { hash } = location;
  const redirect = redirectFor(param, hash);
  const [layout] = useLayout();
  const desktop = useDesktopApp();
  const all = shownPages(SETTINGS_PAGES, desktop);
  const order = shownPages(orderPages(useSettingsOrder()), desktop);
  // With cards the tiles stand in the person's order, without them the list keeps the app's.
  const pages = layout === "flat" ? all : order;
  const column = useRef<HTMLDivElement>(null);
  // A page slides in from the side its tile sits on.
  const shownPage = useRef(page);
  const pageDir = useRef<1 | -1>(1);
  if (shownPage.current !== page) {
    if (page && shownPage.current) {
      const ids = pages.map((p) => p.id);
      pageDir.current = ids.indexOf(page) > ids.indexOf(shownPage.current) ? 1 : -1;
    }
    shownPage.current = page;
  }
  // Only a page named in the address counts: /settings alone is the list, or
  // on its way to the page seen last, and must not overwrite it.
  useEffect(() => {
    if (isSettingsPage(param)) writeLastPage(param);
  }, [param]);

  // Where the page column shows beside the list, Settings without a page
  // opens the one seen last. A passive effect, as <Navigate> uses: the router
  // starts listening in a layout effect of its own, which runs after a
  // child's on the first mount.
  useEffect(() => {
    if (page === null && !redirect && column.current?.getClientRects().length) {
      const last = readLastPage();
      const offered = shownPages(SETTINGS_PAGES, desktop);
      navigate(`/settings/${offered.some((p) => p.id === last) ? last : offered[0].id}`, { replace: true });
    }
  }, [page, redirect, navigate, desktop]);

  // A hash such as /settings/integrity#anomalies names a card below the fold,
  // or a field that should take the cursor, and a search result names a card
  // and row to mark. Anything else opens a page at its top, since the scroller
  // is shared by every page.
  const settingsLoaded = settings !== null;
  const handledJump = useRef("");
  useEffect(() => {
    if (!settingsLoaded) return;
    const jump = (location.state as { jump?: SearchJump } | null)?.jump;
    const anchor = hash.replace(/^#/, "");
    if (jump && handledJump.current !== location.key) {
      handledJump.current = location.key;
      const content = column.current;
      const land = (target: HTMLElement) => {
        // jsdom has no scrollIntoView.
        target.scrollIntoView?.({ block: "center" });
        markHit(target);
        // Cards that load their own settings grow after the jump, this one or
        // those above it, so the target is centred again while they settle.
        if (content && typeof ResizeObserver !== "undefined") {
          const settle = new ResizeObserver(() => target.scrollIntoView({ block: "center" }));
          settle.observe(content);
          window.setTimeout(() => settle.disconnect(), 1200);
        }
      };
      const missing = () => push(t("settings.search.notShown").replace("{name}", jump.row ?? jump.card ?? ""), "warn");
      if (jump.card) {
        if (!content) {
          missing();
          return;
        }
        return awaitJumpTarget(content, jump, JUMP_WAIT_MS, land, missing);
      }
      const target = content && jump.row ? jumpTarget(content, jump) : null;
      if (target) {
        land(target);
        return;
      }
    }
    if (anchor) {
      const target = document.getElementById(anchor);
      if (target instanceof HTMLInputElement) {
        target.scrollIntoView?.({ block: "center" });
        target.focus();
      } else {
        target?.scrollIntoView?.({ block: "start" });
      }
      return;
    }
    document.getElementById("bv-main")?.scrollTo?.({ top: 0 });
  }, [location, hash, settingsLoaded, page]); // eslint-disable-line react-hooks/exhaustive-deps

  // The address names its page before the settings arrive: a redirect that
  // waited for them would fire after a tap that already left Settings, and
  // replace the page that tap opened.
  if (redirect) return <Navigate to={`/settings/${redirect}`} replace />;
  if (page && !all.some((p) => p.id === page)) return <Navigate to="/settings" replace />;

  const Page = page && PAGE_COMPONENTS[page];

  return (
    <>
      <PageTitle>{t("settings.title")}</PageTitle>
      <SettingsNav
        data-new="settings-tiles"
        groups={groupTiles(all).map(({ group, pages: rows }) => ({
          title: t(GROUP_TITLE[group]),
          items: rows.map((p) => ({ id: p.id, label: t(p.label), glyph: p.icon, href: withinBase(`/settings/${p.id}`) })),
        }))}
        value={page}
        label={t("settings.title")}
        backHref={withinBase("/settings")}
        order={order.map((p) => p.id)}
        onReorder={writeOrder}
        text={componentText(lang).settingsNav}
        onChange={(next) => navigate(next ? `/settings/${next}` : "/settings")}
        className="grow"
      >
        <div ref={column} data-settings-content className={PAGE_SHELL_RESPONSIVE}>
          {loadError ? (
            <div className="flex flex-col items-start gap-2">
              <p className="text-sm text-statusFail">
                {t(loadError === "import" ? "settings.importReloadFailed" : "settings.loadFailed")}
              </p>
              <Button label={t("anomaly.retry")} labelKey="anomaly.retry" onClick={loadSettings} />
            </div>
          ) : !settings ? (
            <p className="text-sm text-stone-textMuted">{t("dashboard.checking")}</p>
          ) : (
            <>
              <SettingsSearch pages={pages} />
              {Page && (
                // Keyed on the page, so the slide replays on every change of page.
                <div
                  key={page}
                  data-settings-page
                  className="flex flex-col gap-6 md:gap-10 glim-tab-slide"
                  style={{ "--tab-dir": pageDir.current } as CSSProperties}
                >
                  <SettingsStoreContext.Provider value={{ ...store, settings }}>
                    <Page />
                  </SettingsStoreContext.Provider>
                </div>
              )}
              {store.confirmDialog}
            </>
          )}
        </div>
      </SettingsNav>
    </>
  );
}
