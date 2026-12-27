// What hands out or creates key material, or deletes backups for good, is
// refused to the session the phone app opens this instance with, since the
// group's words alone must not reach a key or the backups. The person signs in
// at this instance's own interface and does it again from there. A page
// opened through the relay cannot sign in, so there the person is only told
// where to go.
import type { ReactNode } from "react";
import { ServiceLogo } from "../components/ServiceLogo";
import { InstanceMark } from "../pages/instances/InstanceCard";
import { logout, openedThroughRelay } from "./api";
import { useT } from "./i18n";
import { useToast } from "./toast";
import { useConfirm } from "./useConfirm";

/**
 * useOwnLogin offers the sign-in a refused call needs. `handled` takes the
 * answer and asks the person to sign in when it is "own-login-needed"; the
 * caller then has nothing more to say about it, and `declined` runs when the
 * person does not sign in. Signing in drops the phone's session, and the login
 * screen comes up on the same page.
 */
export function useOwnLogin(): {
  handled: (answer: { code?: string }, declined?: () => void) => boolean;
  dialog: ReactNode;
} {
  const { t } = useT();
  const { confirm, confirmDialog } = useConfirm();
  const { push } = useToast();

  async function offer(declined?: () => void) {
    if (openedThroughRelay()) {
      push(t("auth.relayLoginNeeded"), "fail");
      declined?.();
      return;
    }
    const yes = await confirm(t("secrets.ownLoginNeeded"), {
      picture: <ServiceLogo mark={<InstanceMark className="[--instance-logo:4.5rem]" />} />,
      confirmLabel: t("secrets.signInHere"),
      confirmLabelKey: "auth.signIn",
    });
    if (!yes) {
      declined?.();
      return;
    }
    await logout().catch(() => undefined);
    window.location.reload();
  }

  return {
    handled: (answer, declined) => {
      if (answer.code !== "own-login-needed") return false;
      void offer(declined);
      return true;
    },
    dialog: confirmDialog,
  };
}
