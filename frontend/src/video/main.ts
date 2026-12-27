import "@fontsource-variable/schibsted-grotesk";
import { mount } from "svelte";
import "../app.css";
import { messagesFor } from "../i18n";
import { device } from "../input/device.svelte";
import { applyMotion } from "../motion.svelte";
import { runHost } from "../player/host";
import { applyScale } from "../scale.svelte";
import { applyHighlight, applyTheme } from "../themes";
import { link } from "./link";
import Overlay from "./Overlay.svelte";

// Written by cmd/tivilauncher-video, which shows this page twice: under the video, to get
// the keys, and above it.
const query = new URLSearchParams(location.search);
const t = messagesFor(query.get("language") ?? "");
const target = document.getElementById("app")!;

applyTheme(query.get("theme") ?? "");
applyHighlight(query.get("highlight") ?? "");
applyScale(Number(query.get("scale")));
applyMotion();
device.follow(query.get("device") ?? (query.has("pad") ? "pad" : ""));
device.language = t.locale;
document.documentElement.dataset.over = "";
document.documentElement.lang = t.locale;

if (query.get("role") === "host") runHost();
else {
  document.documentElement.classList.add("overlay");
  if (import.meta.env.DEV && !query.has("role")) {
    void import("./dev").then(async ({ simulated }) => mount(Overlay, { target, props: { t, link: simulated, start: await simulated.state() } }));
  } else {
    // Without an answer, the first news tell what plays.
    void link
      .state()
      .catch(() => undefined)
      .then((start) => mount(Overlay, { target, props: { t, link, start } }));
  }
}
