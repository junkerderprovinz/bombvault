import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";

import { olderCss } from "./olderCss.ts";

/** Puts x.older.css next to x.css, for lib/olderStyles.ts to load. */
function olderStylesheet(): Plugin {
  return {
    name: "bombvault-older-stylesheet",
    enforce: "post",
    generateBundle(_, bundle) {
      for (const file of Object.values(bundle)) {
        if (file.type !== "asset" || !file.fileName.endsWith(".css")) continue;
        const fileName = file.fileName.replace(/css$/, "older.css");
        this.emitFile({ type: "asset", fileName, source: olderCss(String(file.source)) });
      }
    },
  };
}

export default defineConfig({
  plugins: [react(), olderStylesheet()],
  base: "./",
  build: {
    outDir: "dist",
    emptyOutDir: false,
  },
  server: {
    proxy: {
      "/api": {
        target: "https://localhost:3443",
        secure: false,
      },
    },
  },
});
