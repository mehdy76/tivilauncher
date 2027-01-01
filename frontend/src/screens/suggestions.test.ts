import { expect, test } from "vitest";
import t from "../i18n/fr";
import { weatherTextsFor } from "../modules/weather/texts";
import type { Snapshot } from "../types";
import fr from "./assistant.fr";
import { suggestions } from "./suggestions";

const bare = {
  news: { articles: null }, weather: { place: null }, qbittorrent: { torrents: [] }, tesla: { car: null }, twitch: { items: null },
  youtube: { items: { recent: null } }, jellyfin: { items: { resume: null } },
} as unknown as Snapshot;

test("without anything, the general examples", () => expect(suggestions(bare, fr, t)).toEqual(fr.examples));

test("names of this TV come first", () => {
  const full = {
    ...bare,
    news: { articles: [{}] }, weather: { place: {} }, twitch: { items: [{ name: "Domingo" }] },
    youtube: { items: { recent: [{ channel: "Live", live: true }, { channel: "Micode", live: false }] } },
    jellyfin: { items: { resume: [{ title: "Severance" }] } },
  } as unknown as Snapshot;
  expect(suggestions(full, fr, t)).toEqual([
    fr.suggest.resume("Severance"), fr.suggest.channel("Micode"), fr.suggest.news, weatherTextsFor(t).suggestion,
  ]);
  const long = { ...full, jellyfin: { items: { resume: [{ title: "x".repeat(60) }] } } } as unknown as Snapshot;
  expect(suggestions(long, fr, t)[1]).toBe(fr.suggest.stream("Domingo"));
});
