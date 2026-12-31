import { Navigate, Outlet, useLocation } from "react-router-dom";
import { Sidebar } from "../components/Sidebar";
import { BottomNav } from "../components/mobile/BottomNav";
import { useEffect, useMemo, useRef, useState, useCallback } from "react";
import { getSettings, getAuth, getHealth, getDesktopStart, type AuthStatusResponse, type Settings } from "../lib/api";
import { useIsDesktop } from "../lib/useMediaQuery";
import { ANDROID, DESKTOP, RESCUE, desktopOnly, serverOnly, usePlatform } from "../lib/usePlatform";
import { SignInReauthWindow } from "@glimstone/react/SignInReauthWindow";
import { LoginPage } from "../pages/Login";
import { StartUnlock } from "../pages/StartUnlock";
import { FirstStart } from "../pages/FirstStart";
import { AppWindowBar } from "../components/AppWindowBar";
import { QuickSearch } from "../components/QuickSearch";
import { drawsOwnFrame, inAppWindow } from "../lib/desktopWindow";
import { useT } from "../lib/i18n";
import { reauthClient, signIn } from "../lib/signInKit";
import { reauthText } from "../lib/signInWords";
import { WhatsNewHost } from "../pages/settings/WhatsNew";
import { WhatsNewDots } from "../components/WhatsNewDots";
import { AnomalyProvider } from "../lib/useAnomalies";
import { AttentionProvider } from "../lib/attentionProvider";
import { InstanceNameContext } from "../lib/instanceName";
import { SessionContext } from "../lib/session";
import { sync as syncDisplayPrefs } from "../lib/displayPrefs";
import { beginWhatsNew, openWhatsNew } from "../lib/whatsNewStore";

// The last BombVault version this browser has seen. The "What's new" window
// opens once when the running version differs.
const LAST_SEEN_VERSION_KEY = "bombvault.lastSeenVersion";

// releaseTag reduces a build version such as "v5.0.0+main.fcc0544" to the
// release tag "v5.0.0". The release notes are published under that tag, and
// comparing tags keeps a :latest rebuild with a new short SHA from reopening
// the window. It returns null for "dev", "0.0.0" and anything without an x.y.z
// core.
function releaseTag(version: string): string | null {
  const m = version.match(/\d+\.\d+\.\d+/);
  if (!m || m[0] === "0.0.0") return null;
  return `v${m[0]}`;
}

// "blocked" means a password is set and this browser is not signed in.
type AuthGateState = "loading" | "pass" | "blocked" | "sealed";

// Somebody let in because the sign-in is turned off has no session to end.
function offersSignOut(auth: AuthStatusResponse): boolean {
  return auth.enabled && !auth.signInOff;
}

function needsSignIn(auth: AuthStatusResponse): boolean {
  return auth.enabled && !auth.authed && !auth.waitsForKey;
}

export function Layout() {
  const [settings, setSettings] = useState<Settings | null>(null);
  const [authGate, setAuthGate] = useState<AuthGateState>("loading");
  const [signOutOffered, setSignOutOffered] = useState(false);
  // A page opened through the relay can neither sign in nor out.
  const [relayed, setRelayed] = useState(false);
  // The running release tag, for the release notes in the What's new window.
  const [release, setRelease] = useState<string | null>(null);
  const location = useLocation();
  const platform = usePlatform();
  const desktopApp = platform === DESKTOP;
  const phone = platform === ANDROID;
  // Asked from the first render on, since the redirect from / drops the query
  // it reads.
  const ownFrame = drawsOwnFrame();
  // The page wrapper remounts per section, so moving between Settings pages
  // keeps the page and its loaded settings.
  const section = location.pathname.split("/")[1];
  // the one chrome switch: at/above Tailwind's md breakpoint the
  // desktop shell renders exactly as it always has; below it the mobile shell
  // renders in its place. The breakpoint literal lives only in
  // lib/useMediaQuery.ts, and this hook call is its only consumer; a second
  // js breakpoint anywhere else would let the two chrome systems disagree for
  // the 1px window where their answers differ.
  const isDesktop = useIsDesktop();

  // Tap-on-active: tapping the already-active destination scrolls
  // the main scroller back to the top instead of navigating. The scroller is
  // this component's <main id="bv-main"> below, so the mechanism lives here
  // and the chrome surfaces receive it as a prop; they never query the DOM
  // for the scroller themselves. `?.` guards the guarded: the element exists
  // in every state this can be called from, but a callback that throws because
  // of a render-order surprise is worse than a no-op.
  const scrollMainToTop = useCallback(() => {
    document.getElementById("bv-main")?.scrollTo({ top: 0 });
  }, []);

  // Ref on the shell root: the keyboard mechanism's focus listeners attach
  // here (not document-wide), so they exist only while a shell is rendered.
  const shellRef = useRef<HTMLDivElement>(null);

  // The keyboard mechanism; one listener set at Layout level:
  // a per-component listener would multiply with every new input-bearing page
  // and drift exactly the way duplicated logic does.
  //
  // Why it exists at all: index.html's `interactive-widget=resizes-content`
  // viewport meta makes the layout viewport shrink when the Android keyboard
  // opens, and the h-dvh root tracks that shrinkage; but a focused field can
  // still end up above the shrunken scroller's visible area if it sat below
  // the fold before the keyboard opened. This mechanism guarantees the field
  // the user is typing into stays visible: when the visual viewport resizes
  // while a text field inside the shell holds focus, that field is scrolled
  // back into view within the bv-main scroller (block "nearest"; never a
  // jump, only the minimal scroll that reveals it), deferred to the next
  // frame so the resize has settled and the browser's own scroll anchoring
  // has had its pass first.
  //
  // The mechanism only ever scrolls (no layout mutation, no focus stealing;
  // the failure class it could add is an availability one, and scrolling is
  // the gentlest possible response). The visualViewport presence guard is the
  // jsdom discipline (lib/testSetup/matchMedia.ts): environments without the
  // API; jsdom, old browsers; no-op the whole mechanism.
  //
  // Attachment discipline: active only on the mobile branch (desktop never
  // pays the cost, and a desktop resize is a window resize the browser
  // already handles), and only while the shell actually renders; hence the
  // authGate dependency, because blocked/loading render no shell root at all.
  // Every listener added here is removed in the cleanup, so a branch switch
  // or unmount tears the whole set down (asserted by mobileShellSource.test).
  useEffect(() => {
    if (isDesktop || authGate !== "pass") return;
    const root = shellRef.current;
    if (!root) return;
    // The field currently holding focus, or null. focusout carries
    // relatedTarget (where focus is going), so a hop between two fields
    // never blips the tracking through null.
    let focusedField: HTMLElement | null = null;
    const isTextField = (el: EventTarget | null): el is HTMLElement => {
      if (!(el instanceof HTMLElement)) return false;
      if (el.isContentEditable) return true;
      if (el.tagName === "TEXTAREA") return true;
      if (el.tagName === "INPUT") {
        // Buttons and pickers open no keyboard; tracking them would scroll
        // on pure UI clicks.
        const type = (el as HTMLInputElement).type;
        return type !== "checkbox" && type !== "radio" && type !== "button" && type !== "submit" && type !== "file";
      }
      return false;
    };
    const onFocusIn = (e: FocusEvent) => {
      if (isTextField(e.target)) focusedField = e.target;
    };
    const onFocusOut = (e: FocusEvent) => {
      if (isTextField(e.relatedTarget)) return;
      focusedField = null;
    };
    // The guard is the contract: without visualViewport there is no resize
    // signal to listen to, and synthesizing one (polling innerHeight) is the
    // kind of cleverness that fires spuriously on desktop-browser chrome.
    if (typeof window === "undefined" || typeof window.visualViewport === "undefined") return;
    const viewport = window.visualViewport;
    // TS's lib types keep `| null` after the typeof guard, and some engines
    // report the property as null rather than absent; the bail-out covers
    // both shapes of "no visual viewport here".
    if (!viewport) return;
    const onViewportResize = () => {
      if (!focusedField) return;
      // Next frame: the resize event lands before the layout viewport has
      // settled; scrolling in the same tick measures a stale box.
      requestAnimationFrame(() => {
        focusedField?.scrollIntoView({ block: "nearest" });
      });
    };
    root.addEventListener("focusin", onFocusIn);
    root.addEventListener("focusout", onFocusOut);
    viewport.addEventListener("resize", onViewportResize);
    return () => {
      root.removeEventListener("focusin", onFocusIn);
      root.removeEventListener("focusout", onFocusOut);
      viewport.removeEventListener("resize", onViewportResize);
    };
  }, [isDesktop, authGate]);

  // Runs on mount and again after a successful login.
  const checkAuth = useCallback(() => {
    getAuth()
      .then((res) => {
        setSignOutOffered(offersSignOut(res));
        setRelayed(res.relayed === true);
        if (res.waitsForKey) {
          setAuthGate("sealed");
        } else if (needsSignIn(res)) {
          setAuthGate("blocked");
        } else {
          setAuthGate("pass");
        }
      })
      .catch(() => {
        // A failed probe lets the app through instead of stranding it on the
        // login screen; the server still enforces auth on every call.
        setAuthGate("pass");
      });
  }, []);

  useEffect(() => {
    checkAuth();
  }, [checkAuth]);

  // The switch for the sign-in decides what this page may still open. The gate
  // only closes here, because the sign-in page opens it once it is done.
  useEffect(
    () =>
      signIn.subscribe(() => {
        getAuth()
          .then((res) => {
            setSignOutOffered(offersSignOut(res));
            if (needsSignIn(res)) setAuthGate("blocked");
          })
          .catch(() => undefined);
      }),
    [],
  );

  // Settings decide which domain tabs the sidebar shows.
  const loadSettings = useCallback(() => {
    getSettings()
      .then((res) => {
        if (res.ok) setSettings(res.settings);
      })
      .catch(() => {
        // Without settings the sidebar only leaves out the VMs and Flash tabs.
      });
  }, []);

  useEffect(() => {
    if (authGate !== "pass") return;
    loadSettings();
  }, [authGate, loadSettings]);

  // Reconcile the look with the server whenever the gate opens. On a
  // password-protected instance the boot-time sync in main.tsx runs before the
  // login and gets a 401, and signing in does not reload the page, so without
  // this the browser would never receive the stored settings. Doing it on every
  // "pass" costs one idempotent GET and keeps this effect from having to know
  // why the gate opened.
  useEffect(() => {
    if (authGate !== "pass") return;
    void syncDisplayPrefs();
  }, [authGate]);

  // Refresh when settings change elsewhere, such as enabling a domain on the
  // Settings page, so the new tab appears without a reload.
  useEffect(() => {
    const onChange = () => loadSettings();
    window.addEventListener("bv:settings-changed", onChange);
    return () => window.removeEventListener("bv:settings-changed", onChange);
  }, [loadSettings]);

  // Open "What's new" on its release notes when the running release differs
  // from the last one this browser saw. A browser's first visit only records
  // the version. The stored value is updated as soon as the window is shown,
  // so it opens once per release.
  useEffect(() => {
    if (authGate !== "pass") return;
    let active = true;
    getHealth()
      .then((h) => {
        if (!active) return;
        const tag = h.version ? releaseTag(h.version) : null;
        if (!tag) return;
        setRelease(tag);
        let last: string | null;
        try {
          last = localStorage.getItem(LAST_SEEN_VERSION_KEY);
        } catch {
          /* no localStorage, so no window */
          return;
        }
        if (last === null) {
          try {
            localStorage.setItem(LAST_SEEN_VERSION_KEY, tag);
          } catch {
            /* ignore */
          }
          return;
        }
        if (last !== tag) {
          try {
            localStorage.setItem(LAST_SEEN_VERSION_KEY, tag);
          } catch {
            /* ignore */
          }
          beginWhatsNew(last);
          openWhatsNew(true);
        }
      })
      .catch(() => {
        /* version is best-effort; no window on a failed health probe */
      });
    return () => {
      active = false;
    };
  }, [authGate]);

  // The desktop app's first start stands before the app as the sign-in does,
  // until it is set up or skipped. Without an answer the app opens.
  const [started, setStarted] = useState<boolean | null>(null);
  useEffect(() => {
    if (!desktopApp || authGate !== "pass") return;
    let alive = true;
    getDesktopStart().then(
      (res) => alive && setStarted(res.done),
      () => alive && setStarted(true),
    );
    return () => {
      alive = false;
    };
  }, [desktopApp, authGate]);
  const startDone = useCallback(() => setStarted(true), []);
  const session = useMemo(() => ({ endable: signOutOffered && !relayed, relayed }), [signOutOffered, relayed]);

  // Where the desktop app's window has no native frame, the page draws its
  // title bar on every screen. The platform is only known after the sign-in,
  // the window's own address before it.
  const windowBar = (desktopApp || inAppWindow()) && ownFrame ? <AppWindowBar /> : null;

  // Render nothing until the auth probe answers, so app content never flashes.
  if (authGate === "loading") {
    return null;
  }

  // Auth is on and not authenticated; show the login screen. This branch
  // returns before the shell root below, which is why login never renders a
  // Sidebar or bottom bar: the guarantee is structural, not CSS.
  if (authGate === "blocked") {
    return (
      <>
        {windowBar}
        <LoginPage onLogin={checkAuth} />
      </>
    );
  }
  if (authGate === "sealed") {
    return (
      <>
        {windowBar}
        <StartUnlock onOpen={checkAuth} />
      </>
    );
  }

  if (desktopApp && started === null) return windowBar;
  if (desktopApp && !started)
    return (
      <>
        {windowBar}
        <FirstStart onDone={startDone} />
      </>
    );

  const page = (
    <SessionContext.Provider value={session}>
      <InstanceNameContext.Provider value={settings?.instanceName ?? ""}>
        {platform === RESCUE ? (
          <Navigate to="/rescue" replace />
        ) : (desktopApp || phone) && serverOnly(location.pathname) ? (
          <Navigate to="/backups" replace />
        ) : phone && desktopOnly(location.pathname) ? (
          <Navigate to="/backups" replace />
        ) : platform !== "" && !desktopApp && !phone && desktopOnly(location.pathname) ? (
          <Navigate to="/dashboard" replace />
        ) : (
          <Outlet />
        )}
      </InstanceNameContext.Provider>
    </SessionContext.Provider>
  );

  // The scroller; per-page content (the Outlet subtree) must never know which
  // chrome is mounted around it, so each branch keeps its own `main` contract
  // and both carry the `bv-main` id, the stable scroll target the bottom bar
  // addresses (tap-on-active). A page cannot tell, and a resize across the
  // breakpoint re-attaches to the same id either way.
  // It is positioned so that text for screen readers scrolls along with it
  // and cannot stretch the document.
  const scroller = isDesktop ? (
    <main id="bv-main" className="relative -mt-4 flex-1 flex flex-col overflow-y-auto min-w-0">
      {/* `main` is the scroll container. It and the route wrapper are flex
          columns so a short page can fill the height and push a footer to the
          bottom (Settings does this with AboutFooter); other pages render at
          their natural height. */}
      {/* The scroll container reaches up through the gutter and the page
          pads its top by the same 1rem, so the first card's edge meets the
          rail's top line and the badge on that edge is not cut off. The last
          card ends level with the rail, so there is no bottom padding. The
          start padding tops the gutter up to 2rem, GlimStone's --space-12
          between the settings list and its page, so the rail, the list and
          the page stand evenly apart. */}
      <div key={section} className="glim-page-enter flex-1 flex flex-col ps-4 pe-8 pt-4 pb-0">
        {page}
      </div>
    </main>
  ) : (
    // Mobile: `main` carries the 16px gutter itself and the per-route wrapper
    // stays padding-free. No bottom padding, the same call the desktop branch
    // makes above: a scroller that keeps 16px under the column clamps a
    // sticky action bar 16px short of the bottom bar and leaves a strip of
    // scrolling page visible between the two. With the column ending on the
    // bar, the page's flush end reaches the nav exactly when its scroll does.
    //
    // The side paddings take the safe-area insets over the same 1rem floor,
    // the pattern the bottom bar's card uses: with viewport-fit=cover the
    // layout viewport runs under a landscape phone's side notch, and the
    // scroller is the surface whose content would slide beneath it. max()
    // with the 1rem gutter floor renders identically wherever the inset is
    // 0px, so plain phones and desktops are unchanged.
    //
    // scroll-padding-bottom keeps the sticky action bar out of the resting
    // place a keyboard scroll lands on: without it the browser parks a
    // focused control at the bottom edge, where an opaque bar is painted over
    // it (WCAG 2.2, focus not obscured).
    <main
      id="bv-main"
      className="relative flex-1 flex flex-col overflow-y-auto p-4 pb-0 scroll-pb-[var(--sticky-action-h)] pl-[max(1rem,var(--safe-area-left))] pr-[max(1rem,var(--safe-area-right))] min-w-0"
    >
      <div key={section} className="glim-page-enter flex-1 flex flex-col">
        {page}
      </div>
    </main>
  );

  // The gutter sits on the frame around the rail and the content, so one value
  // spaces both from the window edge and from each other. It is GlimStone's
  // --page-gutter (1rem, `p-4`), the same in every app that uses the design
  // language. The content's own padding is a separate distance.
  //
  // The shell root uses `h-dvh` so it tracks the visual viewport as mobile
  // browser chrome collapses and expands; on desktop dvh equals the viewport
  // height, so the desktop shell renders unchanged. The flex direction is the
  // chrome switch's other half: desktop is the historical row (rail | main)
  // plus the house gutter; mobile stacks the scroller over its normal-flow
  // bottom bar (the bar is a flex sibling of `main`, never a fixed overlay,
  // so the browser reserves its height and the scroller ends above it by
  // construction).
  //
  // The desktop frame's side paddings take the same safe-area max() the
  // phone main does: the frame is the chrome a landscape phone renders once
  // the width breakpoint matches, and viewport-fit=cover puts its rail and
  // content under the side notch without it. On a real desktop env() reads
  // 0px and max() leaves the 1rem gutter, so the desktop rendering is
  // unchanged. The phone branch keeps its plain flex-col; its main and the
  // bottom bar's card each carry their own insets.
  //
  // Inside the gate, so a browser that may not enter polls nothing. The rail's
  // counts and the dashboard cards read the same figures from here.
  return (
    <AnomalyProvider>
      <AttentionProvider settings={settings}>
        <div
          ref={shellRef}
          className={`flex h-dvh overflow-hidden glim-shell bg-stone-ground ${
            isDesktop
              ? "gap-4 p-4 pl-[max(1rem,var(--safe-area-left))] pr-[max(1rem,var(--safe-area-right))]"
              : "flex-col"
          }`}
        >
          {/* Exactly one chrome surface is rendered. The other is left out of
              the tree instead of hidden with CSS: a display:none sidebar would
              still run its subscriptions and its label engine below the
              breakpoint. The window sits outside the switch because it belongs
              to both shells. */}
          {isDesktop ? (
            <>
              <Sidebar settings={settings} authEnabled={session.endable} desktop={phone ? "android" : desktopApp} />
              {scroller}
            </>
          ) : (
            <>
              {scroller}
              <BottomNav scrollMainToTop={scrollMainToTop} />
            </>
          )}
          {windowBar}
          <WhatsNewDots />
          <WhatsNewHost version={release} />
          <QuickSearch settings={settings} desktopApp={desktopApp} />
          <ReauthWindow />
        </div>
      </AttentionProvider>
    </AnomalyProvider>
  );
}

/** ReauthWindow asks for the password again when a change wants a fresh sign-in, the kit's own and BombVault's. */
function ReauthWindow() {
  const { t, lang } = useT();
  return <SignInReauthWindow api={reauthClient} text={reauthText(t, lang)} />;
}
