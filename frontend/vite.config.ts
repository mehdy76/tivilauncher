import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [svelte()],
  test: { css: true }, // or the themes would be empty in their test
  server: { fs: { allow: [".", "../brand"] } },
  build: {
    target: "chrome120",
    emptyOutDir: true,
    // The players are pages of their own, served by cmd/tivilauncher-twitch and -video,
    // like the windows of cmd/tivilauncher-config and cmd/tivilauncher-setup.
    rolldownOptions: {
      input: ["index.html", "player.html", "config.html", "setup.html", "browser.html", "video.html", "src/browser/page/page.ts"],
      // cmd/tivilauncher-browser looks for it by name, to run it in the pages.
      output: { entryFileNames: ({ name }) => (name === "page" ? "page.js" : "assets/[name]-[hash].js") },
    },
  },
});
