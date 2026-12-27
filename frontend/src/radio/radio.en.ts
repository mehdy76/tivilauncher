import type { RadioTexts } from "./radio.fr";

const en: RadioTexts = {
  title: "Radio",
  listening: (name) => `Playing: ${name}`,
  loading: (name) => `${name}: connecting…`,
  retrying: (name) => `${name} does not answer, trying again…`,
  offline: (name) => `${name}: no Internet access, it resumes when it is back`,
  held: (name) => `${name}: paused`,
  choose: "Choose a station",
  playing: "Playing",
  connecting: "Connecting…",
  failing: "No answer",
  waiting: "Offline",
  paused: "Paused",
  hint: "OK: listen or stop · Hold OK: favourite",
  favourite: "Favourite",
};

export default en;
