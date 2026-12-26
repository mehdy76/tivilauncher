import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [svelte()],
  server: { fs: { allow: [".", "../brand"] } },
  build: {
    target: "chrome120",
    emptyOutDir: true,
    // The player is a page of its own, served by cmd/tivilauncher-twitch,
    // like the windows of cmd/tivilauncher-config and cmd/tivilauncher-setup.
    rolldownOptions: { input: ["index.html", "player.html", "config.html", "setup.html"] },
  },
});
