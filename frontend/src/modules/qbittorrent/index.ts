import type { Module } from "../module";
import { bare } from "./address";
import { downloads } from "./discover";
import { tileIcon } from "./icons";
import { QBittorrentPage } from "./page.svelte";
import Screens from "./Screens.svelte";
import { qbittorrentTextsFor } from "./texts";
import { cardOf, factsOf, hue } from "./torrents";

/** The downloads of qBittorrent, for the core. */
export const qbittorrent: Module<QBittorrentPage> = {
  id: "qbittorrent",
  hue,
  icon: tileIcon,
  screens: ["qbittorrent", "qbittorrent-setup"],
  setting: {
    menu: "services",
    group: "qbittorrent",
    id: "qbittorrent-setup",
    words({ qbittorrent: { url } }, t) {
      const { form, setting } = qbittorrentTextsFor(t);
      return { label: form.title, value: url ? bare(url) : setting.none, help: setting.help, summary: url ? setting.summary : "" };
    },
  },
  card: cardOf,
  // The weather has that place.
  glance: () => undefined,
  facts: factsOf,
  suggestion: ({ qbittorrent: { torrents } }, t) => (torrents?.some(({ progress }) => progress < 1) ? qbittorrentTextsFor(t).suggestion : ""),
  discover: [downloads],
  page: (context) => new QBittorrentPage(context),
  Screens,
};
