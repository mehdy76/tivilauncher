import "@fontsource-variable/schibsted-grotesk";
import { mount } from "svelte";
import "../app.css";
import { messagesFor } from "../i18n";
import { device } from "../input/device.svelte";
import { applyMotion } from "../motion.svelte";
import { applyScale } from "../scale.svelte";
import { applyHighlight, applyTheme } from "../themes";
import { follow, send } from "./link";
import Overlay from "./Overlay.svelte";
import { Session } from "./session.svelte";
import { wordsFor } from "./words";

// The window that cmd/tivilauncher-browser shows over a site, for its menus.
const query = new URLSearchParams(location.search);
const t = messagesFor(query.get("language") ?? "");

applyTheme(query.get("theme") ?? "");
applyHighlight(query.get("highlight") ?? "");
applyScale(Number(query.get("scale")));
applyMotion();
document.documentElement.lang = device.language = t.locale;
document.documentElement.classList.add("clear");

const develop = import.meta.env.DEV;
const session = new Session(wordsFor(t.locale), t, query.get("keyboard") ?? "", develop ? (order) => console.log(order) : send);
mount(Overlay, { target: document.getElementById("app")!, props: { session } });

if (develop) void import("./dev").then(({ simulate }) => simulate(session, query.get("show") ?? "menu"));
else void follow((scene) => session.change(scene), (key) => session.press(key));
