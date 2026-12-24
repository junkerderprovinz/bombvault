// Ending the session, for the sidebar's foot and the last row of Settings on a
// phone. The layout knows whether there is one to end and hands it down.
import { createContext } from "react";
import { signOut as endSession } from "./api";

export interface SessionView {
  /** Somebody signed in here and can sign out. */
  endable: boolean;
  /** The page came through the relay, where nobody signs in or out. */
  relayed: boolean;
}

export const SessionContext = createContext<SessionView>({ endable: false, relayed: false });

/** signOut clears this browser's cookie and reloads, which brings the login screen back. */
export async function signOut(): Promise<void> {
  await endSession();
  const g = globalThis as unknown as { location: { reload(): void } };
  g.location.reload();
}
