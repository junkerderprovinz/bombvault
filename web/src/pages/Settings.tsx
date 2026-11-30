import { useEffect, useRef, useState, type CSSProperties } from "react";
import { Button } from "../components/Button";
import { PageTitle } from "../components/PageTitle";
import { PAGE_SHELL_RESPONSIVE } from "../lib/pageShell";
import { useT } from "../lib/i18n";
import { useToast } from "../lib/toast";
import { Navigate, useLocation, useParams } from "react-router-dom";
import { SettingsRail, useRailForm } from "../components/SettingsRail";
import { SettingsSearch, awaitJumpTarget, jumpTarget, markHit, type SearchJump } from "./settings/SettingsSearch";
import {
  FALLBACK_PAGE,
  isSettingsPage,
  orderPages,
  redirectFor,
  useSettingsOrder,
  writeLastPage,
  writeOrder,
  type SettingsPageId,
} from "./settings/settingsPages";
import { SettingsStoreContext, useSettingsStore } from "./settings/settingsStore";
import { PAGE_COMPONENTS } from "./settings/pages";

/** How long a jump waits for a card that appears after the page, before it
 *  says the card is not on screen. */
const JUMP_WAIT_MS = 3000;

// bv-convention-exception: page-uses-page-shell: the rail stands beside the
// page or above it, and the content column carries PAGE_SHELL_RESPONSIVE.
export function SettingsPage() {
  const { t } = useT();
  const { push } = useToast();
  const store = useSettingsStore();
  const { settings, loadError, loadSettings } = store;

  const { page: param } = useParams();
  const page: SettingsPageId = isSettingsPage(param) ? param : FALLBACK_PAGE;
  const location = useLocation();
  const { hash } = location;
  const redirect = redirectFor(param, hash);
  const order = useSettingsOrder();
  const pages = orderPages(order);
  const [frame, setFrame] = useState<HTMLDivElement | null>(null);
  const railForm = useRailForm(frame);
  // A page slides in from the side its tile sits on in the rail.
  const shownPage = useRef(page);
  const pageDir = useRef<1 | -1>(1);
  if (shownPage.current !== page) {
    const ids = pages.map((p) => p.id);
    pageDir.current = ids.indexOf(page) > ids.indexOf(shownPage.current) ? 1 : -1;
    shownPage.current = page;
  }
  // Only a page named in the address counts: /settings alone is on its way to
  // the page seen last and must not overwrite it.
  useEffect(() => {
    if (isSettingsPage(param)) writeLastPage(param);
  }, [param]);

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
      const content = document.querySelector<HTMLElement>("[data-settings-content]");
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

  if (loadError) {
    return (
      <div className={`${PAGE_SHELL_RESPONSIVE} flex flex-col items-start gap-2`}>
        <PageTitle>{t("settings.title")}</PageTitle>
        <p className="text-sm text-statusFail">
          {t(loadError === "import" ? "settings.importReloadFailed" : "settings.loadFailed")}
        </p>
        <Button label={t("anomaly.retry")} labelKey="anomaly.retry" onClick={loadSettings} />
      </div>
    );
  }

  if (!settings) {
    return (
      <div className="max-w-3xl">
        <p className="text-sm text-stone-textMuted">{t("dashboard.checking")}</p>
      </div>
    );
  }

  const Page = PAGE_COMPONENTS[page];

  // The column stands as far from the page as the sidebar stands from it.
  return (
    <div
      ref={setFrame}
      className={`flex min-w-0 flex-1 ${railForm === "strip" ? "flex-col gap-4" : "gap-3 md:gap-5"}`}
    >
      <SettingsRail
        items={pages.map((p) => ({ id: p.id, label: t(p.label), icon: p.icon, to: `/settings/${p.id}` }))}
        active={page}
        label={t("settings.railLabel")}
        form={railForm}
        onReorder={writeOrder}
      />
      <div data-settings-content className={`${PAGE_SHELL_RESPONSIVE} min-w-0 flex-1`}>
      <PageTitle>{t("settings.title")}</PageTitle>
      <SettingsSearch pages={pages} />
      {/* Keyed on the page, so the slide replays on every change of page. */}
      <div
        key={page}
        data-settings-page
        className="flex flex-col gap-6 md:gap-10 glim-tab-slide flex-1"
        style={{ "--tab-dir": pageDir.current } as CSSProperties}
      >
      <SettingsStoreContext.Provider value={{ ...store, settings }}>
        <Page />
      </SettingsStoreContext.Provider>
      </div>
      {store.confirmDialog}
      </div>
    </div>
  );
}
