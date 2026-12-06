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
import { applyStoredLabelModes } from "../lib/controls";
import { applyStoredShape } from "../lib/shape";
import { applyStoredRainbow, watchPageHue } from "../lib/appearance";
import { applyStoredMotionIntensity } from "../lib/motion";
import { ToastProvider } from "../lib/toast";
import { Desk } from "./Desk";
import { installPreview } from "./preview";

// The look stored on this computer before the first paint, or the defaults.
applyStoredTheme();
watchDeviceLook();
applyStoredLanguage();
applyStoredAccent();
applyStoredRainbow();
applyStoredShape();
applyStoredLabelModes();
applyStoredMotionIntensity();
watchPageHue();

// In a browser without the tray around it, a stand-in answers for the service.
if (import.meta.env.DEV) installPreview();

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <I18nProvider>
      <ToastProvider>
        <Desk />
      </ToastProvider>
    </I18nProvider>
  </React.StrictMode>
);
