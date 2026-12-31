import { signInScene, type SignInMark, type SignInScene } from "@glimstone/core";
import logo from "../../public/logo.svg?raw";

/** The paper sheet each of the logo's groups lies on: the case, the flame in its two colours, the bomb with its
 *  fuse, the rivets and the brackets. */
const SHEETS = [0, 2, 2, 3, 1, 1];

function sheeted(svg: string): string {
  const root = new DOMParser().parseFromString(svg, "image/svg+xml").documentElement;
  root.querySelectorAll("svg > g > g > g").forEach((group, i) => group.setAttribute("data-sheet", String(SHEETS[i])));
  return new XMLSerializer().serializeToString(root);
}

/** The logo as the sign-in screens draw it, around the middle of the bomb. */
export const LOGO_MARK: SignInMark = {
  svg: sheeted(logo),
  middle: [418, 433],
  colours: ["#242626", "#4e5051", "#7e8182", "#c6c6c6", "#e2a700"],
};

const KEY = "bv-sign-in-scene";

/** The sign-in screen of this browser. The page is drawn before anybody is signed in, so the server has no say in it. */
export function storedScene(): SignInScene {
  try {
    return signInScene(localStorage.getItem(KEY));
  } catch {
    return signInScene(undefined);
  }
}

export function storeScene(scene: SignInScene): void {
  try {
    localStorage.setItem(KEY, scene);
  } catch {
    // Without storage the choice cannot be kept.
  }
}
