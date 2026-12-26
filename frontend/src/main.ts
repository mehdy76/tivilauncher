import "@fontsource-variable/schibsted-grotesk";
import { mount } from "svelte";
import App from "./App.svelte";
import "./app.css";
import { connect } from "./backend";

// Layouts measure names: the font must be there, but a TV starts without it too.
await document.fonts.load('700 100px "Schibsted Grotesk Variable"').catch(() => []);

const backend = await connect();
mount(App, {
  target: document.getElementById("app")!,
  props: { backend, initial: await backend.snapshot() },
});
document.getElementById("splash")?.remove();
