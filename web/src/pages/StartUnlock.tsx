import { useEffect } from "react";
import { SignInCard } from "@glimstone/react/SignInCard";
import { getAuth, openStart } from "../lib/api";
import { withinBase } from "../lib/base";
import { useT } from "../lib/i18n";
import { cardText } from "../lib/signInWords";

/** How often the page asks whether the server has started, and how many times. */
const POLL_MS = 500;
const POLLS = 240;

/**
 * StartUnlock is the page of a server whose settings came from another machine: it asks for the password or a
 * recovery code once and waits until the server has started. It is drawn as the sign-in page, which may come next.
 */
export function StartUnlock({ onOpen }: { onOpen: () => void }) {
  const { t, lang } = useT();

  // Somebody else may have typed the password in the meantime.
  useEffect(() => {
    const timer = window.setInterval(() => void started().then((yes) => yes && onOpen()), 10 * POLL_MS);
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
      if (await started()) {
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
      onSignIn={open}
    />
  );
}

/** While the server starts nothing answers for a moment, which is no yes. */
async function started(): Promise<boolean> {
  try {
    return !(await getAuth()).waitsForKey;
  } catch {
    return false;
  }
}
