import "@fontsource-variable/schibsted-grotesk";
import { mount } from "svelte";
import "../app.css";
import { messagesFor } from "../i18n";
import { applyTheme } from "../themes";
import Player from "./Player.svelte";

// Written by cmd/tivilauncher-twitch.
const query = new URLSearchParams(location.search);
const token = query.get("token") ?? "";
const t = messagesFor(query.get("language") ?? "");

applyTheme(query.get("theme") ?? "");
document.documentElement.lang = t.locale;
mount(Player, {
  target: document.getElementById("app")!,
  props: {
    channel: query.get("channel") ?? "",
    video: query.get("video") ?? "",
    clip: query.get("clip") ?? "",
    chat: query.get("chat") === "true",
    t,
    close: () => void fetch("/close", { method: "POST", headers: { "X-Token": token } }),
    click: (x: number, y: number) => void fetch(`/click?x=${x}&y=${y}`, { method: "POST", headers: { "X-Token": token } }),
  },
});
