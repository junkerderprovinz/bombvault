import "../lib/storageShim";
import React from "react";
import ReactDOM from "react-dom/client";
import "@fontsource-variable/ibm-plex-sans";
import "@fontsource-variable/noto-sans";
import "@fontsource-variable/noto-sans-arabic";
import "@fontsource-variable/noto-sans-hebrew";
import "@fontsource-variable/noto-sans-thai";
import "../index.css";
import { I18nProvider, applyStoredLanguage } from "../lib/i18n";
import { applyStoredTheme } from "../lib/theme";
import { watchDeviceLook } from "../lib/deviceLook";
import { applyStoredAccent } from "../lib/accent";
import { applyStoredTone } from "../lib/look";
import { applyStoredLabelModes } from "../lib/controls";
import { applyStoredShape } from "../lib/shape";
import { applyStoredRainbow, watchPageHue } from "../lib/appearance";
import { applyStoredMotionIntensity } from "../lib/motion";
import { applyStoredDisco } from "../lib/disco";
import { appBridge } from "./bridge";
import { previewBridge } from "./preview";
import { Launcher } from "./Launcher";

// Marks the page as the phone app's, for the rules only a touch screen needs.
document.documentElement.dataset.app = "";

// The look the settings page keeps, or the followed server's, before the
// first paint; on a fresh install the defaults.
applyStoredTheme();
watchDeviceLook();
applyStoredLanguage();
applyStoredAccent();
applyStoredTone();
applyStoredRainbow();
applyStoredShape();
applyStoredLabelModes();
applyStoredMotionIntensity();
applyStoredDisco();
watchPageHue();

const bridge = appBridge() ?? (import.meta.env.DEV ? previewBridge() : null);

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <I18nProvider>{bridge && <Launcher bridge={bridge} />}</I18nProvider>
  </React.StrictMode>
);
