import { siTesla } from "simple-icons";
import type { Module } from "../module";
import { TeslaPage } from "./page.svelte";
import Screens from "./Screens.svelte";
import { cardOf, factsOf, glanceOf, hue } from "./tesla";
import { teslaTextsFor } from "./texts";

/** The battery, the climate and the heated seats of a car, for the core. */
export const tesla: Module<TeslaPage> = {
  id: "tesla",
  hue,
  icon: siTesla.path,
  screens: ["tesla", "teslasetup"],
  setting: {
    menu: "root",
    group: "apps",
    id: "teslasetup",
    words({ tesla: { signedIn } }, t) {
      const { setting } = teslaTextsFor(t);
      return { label: "Tesla", value: signedIn ? setting.on : setting.none, help: setting.help };
    },
  },
  card: cardOf,
  glance: glanceOf,
  facts: factsOf,
  suggestion: ({ tesla: { car } }, t) => (car ? teslaTextsFor(t).suggestion : ""),
  page: (context) => new TeslaPage(context),
  Screens,
};
