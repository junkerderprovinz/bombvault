import { useEffect } from "react";
import { SignInCard } from "@glimstone/react/SignInCard";
import { getAuth, openStart, type AuthStatusResponse } from "../lib/api";
import { withinBase } from "../lib/base";
import { useT } from "../lib/i18n";
import { signIn } from "../lib/signInKit";
import { LOGO_MARK, storedScene } from "../lib/signInScene";
import { cardText } from "../lib/signInWords";

/** How often the page asks whether the server has started, and how many times. */
const POLL_MS = 500;
const POLLS = 240;
/** What a recovery code looks like. The server draws them from letters and digits that are hard to mix up. */
const RECOVERY_CODE = /^([a-hjkmnp-z2-9][\s-]*){20}$/i;

/**
 * StartUnlock is the page of a server whose settings came from another machine: it asks for the password or a
 * recovery code once and waits until the server has started. The password signs in as well. After a code, or where
 * the sign-in wants a second factor, the sign-in page comes next, so this one is drawn like it.
 */
export function StartUnlock({ onOpen }: { onOpen: () => void }) {
  const { t, lang } = useT();

  // Somebody else may have typed the password in the meantime.
  useEffect(() => {
    const timer = window.setInterval(() => void startedAuth().then((auth) => auth && onOpen()), 10 * POLL_MS);
    return () => window.clearInterval(timer);
  }, [onOpen]);

  async function open({ password }: { password: string }) {
    try {
      const res = await openStart(password);
      if (res.code === "startSecret") return { error: t("startLock.wrong") };
      if (res.code === "startBusy") return { error: t("signin.errors.throttled").replace("{retry}", String(res.retry)) };
      if (!res.ok) return { error: t("signin.failed") };
    } catch {
      return { error: t("signin.failed") };
    }
    for (let i = 0; i < POLLS; i++) {
      const auth = await startedAuth();
      if (auth) {
        if (auth.enabled && !auth.authed && !RECOVERY_CODE.test(password.trim())) await signIn.login(password);
        onOpen();
        return { ok: true as const };
      }
      await new Promise((resolve) => setTimeout(resolve, POLL_MS));
    }
    return { error: t("signin.failed") };
  }

  return (
    <SignInCard
      logo={withinBase("/logo.svg")}
      appName={t("auth.loginTitle")}
      text={{ ...cardText(t, lang), password: t("startLock.secret"), signIn: t("startLock.open"), signingIn: t("startLock.opening") }}
      labelKeys={{ signIn: "startLock.open" }}
      note={t("startLock.waiting")}
      idPrefix="start"
      scene={storedScene()}
      mark={LOGO_MARK}
      onSignIn={open}
    />
  );
}

/** The sign-in of the started server. Until then this page's own server answers, or for a moment nobody does. */
async function startedAuth(): Promise<AuthStatusResponse | null> {
  try {
    const auth = await getAuth();
    return auth.waitsForKey ? null : auth;
  } catch {
    return null;
  }
}
