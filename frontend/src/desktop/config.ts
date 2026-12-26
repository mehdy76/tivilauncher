import { connectConfig } from "./backend";
import Config from "./Config.svelte";
import { show } from "./mount";

const backend = await connectConfig();
const initial = await backend.state();
const { language, theme } = initial.settings.ui;
show(Config, language, theme, { backend, initial, uninstalling: new URLSearchParams(location.search).has("uninstall") });
