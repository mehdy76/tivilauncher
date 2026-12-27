import "@fontsource-variable/schibsted-grotesk";
import { mount } from "svelte";
import "../app.css";
import { messagesFor } from "../i18n";
import { device } from "../input/device.svelte";
import { applyMotion } from "../motion.svelte";
import { applyScale } from "../scale.svelte";
import { applyHighlight, applyTheme } from "../themes";
import { runHost } from "./host";
import { link } from "./link";
import Overlay from "./Overlay.svelte";
import type { Kind } from "./session.svelte";
import Stream from "./Stream.svelte";

// Written by cmd/tivilauncher-twitch, which shows this page several times: see its
// screen_windows.go.
const query = new URLSearchParams(location.search);
const t = messagesFor(query.get("language") ?? "");
const target = document.getElementById("app")!;
const kind = (["video", "clip"] as const).find((name) => query.has(name)) ?? ("channel" satisfies Kind);
const value = query.get(kind) ?? "";
const chat = query.get("chat") === "true";

applyTheme(query.get("theme") ?? "");
applyHighlight(query.get("highlight") ?? "");
applyScale(Number(query.get("scale")));
applyMotion();
device.follow(query.get("device") ?? (query.has("pad") ? "pad" : ""));
device.language = t.locale;
document.documentElement.dataset.over = "";
document.documentElement.lang = t.locale;

if (import.meta.env.DEV && !query.has("role")) {
  document.documentElement.classList.add("overlay");
  void import("./dev").then(({ simulated, simulatedChat }) =>
    mount(Overlay, { target, props: { kind, value: value || "domingo", chat, t, link: simulated, settings: undefined, follow: simulatedChat } }),
  );
} else if (query.get("role") === "host") {
  runHost();
} else if (query.get("role") === "stream") {
  const id = Number(query.get("id"));
  mount(Stream, { target, props: { id, kind, value, silent: query.has("silent"), starting: t.starting(kind === "channel" ? value : "Twitch") } });
} else {
  document.documentElement.classList.add("overlay");
  void link
    .state()
    .catch(() => ({ settings: undefined }))
    .then(({ settings }) => mount(Overlay, { target, props: { kind, value, chat, t, link, settings } }));
}
