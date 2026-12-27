import type { Module } from "../module";
import { WeatherPage } from "./page.svelte";
import Screens from "./Screens.svelte";
import { skyPath } from "./sky";
import { weatherTextsFor } from "./texts";
import { cardOf, factsOf, glanceOf, hue } from "./weather";

/** The weather, for the core. */
export const weather: Module<WeatherPage> = {
  id: "weather",
  hue,
  icon: "M9 2.2a1 1 0 0 1 2 0v1.3a1 1 0 0 1-2 0ZM2.2 9h1.3a1 1 0 0 1 0 2H2.2a1 1 0 0 1 0-2ZM3.6 3.6a1 1 0 0 1 1.4 0l1 1a1 1 0 0 1-1.4 1.4l-1-1a1 1 0 0 1 0-1.4ZM16.4 3.6a1 1 0 0 1 0 1.4l-1 1A1 1 0 0 1 14 4.600l1-1a1 1 0 0 1 1.400 0ZM5.500 12.600a5 5 0 0 1 9.300-4.100 6 6 0 0 0-5.600 3.700 5 5 0 0 0-3.700.400ZM8 22a4.500 4.500 0 1 1 1.900-8.600 5 5 0 0 1 9.500 1.300A3.700 3.700 0 0 1 18.500 22Z",
  screens: ["weather", "city"],
  setting: {
    menu: "home",
    id: "city",
    words({ weather: { place } }, t) {
      const { title, none, help, summary, noSummary } = weatherTextsFor(t).setting;
      return { label: title, value: place?.name ?? none, help, summary: place ? summary(place.name) : noSummary };
    },
  },
  card: (card, snapshot, t) => cardOf(card, snapshot, t),
  glance(snapshot, now, t) {
    const glance = glanceOf(snapshot, now, t);
    return glance && { icon: skyPath(glance.condition, glance.day), value: glance.temperature, words: glance.words, place: glance.place, facts: glance.facts };
  },
  facts: (snapshot, t) => factsOf(snapshot, t),
  suggestion: ({ weather: { place } }, t) => (place ? weatherTextsFor(t).suggestion : ""),
  page: (context) => new WeatherPage(context),
  Screens,
};
