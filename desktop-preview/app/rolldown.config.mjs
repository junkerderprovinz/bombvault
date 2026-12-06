// Bundles app/shim.ts with the e2e staging it plays back into one script the
// main window loads before the app. build.mjs runs it from web/.
import { fileURLToPath } from "node:url";

const here = (p) => fileURLToPath(new URL(p, import.meta.url));

export default {
  input: here("./shim.ts"),
  platform: "browser",
  resolve: {
    alias: {
      "@e2e": here("../../web/e2e"),
      "node:fs": here("./stubs/fs.ts"),
      "node:url": here("./stubs/url.ts"),
      "node:path": here("./stubs/path.ts"),
    },
  },
  external: ["@playwright/test"],
  transform: { define: { "import.meta.url": "location.href" } },
  output: { file: here("../build/frontend/app-shim.js"), format: "iife" },
};
