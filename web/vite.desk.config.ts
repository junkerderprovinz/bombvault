import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// The tray window of the desktop node. The tray serves it from its own assets
// and hands the window's /api requests to the node service on the computer.
export default defineConfig({
  plugins: [react()],
  base: "./",
  build: {
    outDir: "dist-desk",
    emptyOutDir: true,
    rollupOptions: { input: "desk.html" },
  },
});
