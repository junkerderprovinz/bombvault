import { defineConfig } from "vite";

// The page that reads QR codes in the Android app. It ships inside the APK,
// which serves it through WebViewAssetLoader with this directory as the site root.
export default defineConfig({
  base: "/",
  publicDir: false,
  build: {
    outDir: "../android/app/src/main/assets/scanner",
    emptyOutDir: true,
    rollupOptions: { input: "scanner.html" },
  },
});
