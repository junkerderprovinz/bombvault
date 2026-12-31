// Tests run in the node environment by default. A test that needs a real DOM
// opts into jsdom with a `// @vitest-environment jsdom` docblock at the top of
// its file. Test files are excluded from the tsc program (tsconfig.json) and
// transpiled by esbuild for the run.
import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    environment: "node",
    include: ["src/**/*.test.ts", "src/**/*.test.tsx", "olderCss.test.ts"],
    // Room for several waits of testSetup/patience.ts in one test.
    testTimeout: 20_000,
    // Guarded stubs for what jsdom does not implement, each explained in its
    // own header: matchMedia, which lib/useMediaQuery.ts subscribes to during
    // the Layout render, ResizeObserver, which Selector uses to measure the row
    // it sits in, an element's scrollTo, which SelectField's list calls as it
    // closes, getAnimations, which GlimStone's windows ask as they close, and
    // the canvas its sign-in screens draw on.
    // patience sets how long a wait looks for its element.
    setupFiles: [
      "src/lib/testSetup/matchMedia.ts",
      "src/lib/testSetup/resizeObserver.ts",
      "src/lib/testSetup/scrollTo.ts",
      "src/lib/testSetup/getAnimations.ts",
      "src/lib/testSetup/canvas.ts",
      "src/lib/testSetup/patience.ts",
    ],
  },
});
