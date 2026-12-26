import { connectSetup } from "./backend";
import { show, systemLanguage } from "./mount";
import Setup from "./Setup.svelte";

const backend = await connectSetup();
const language = systemLanguage();
show(Setup, language, "velvet", { backend, state: await backend.state(), language });
