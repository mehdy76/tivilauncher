import type { DiscoverTexts } from "./discover.fr";

const en: DiscoverTexts = {
  tabs: { discover: "Discover", apps: "Apps" },
  rows: {
    hero: "Right now",
    resume: "Continue watching",
    live: "Live on Twitch",
    videos: "Your YouTube subscriptions",
    "video-ideas": "To discover on YouTube",
    news: "News",
    "item-ideas": "Jellyfin suggestions",
    latest: "Latest additions to Jellyfin",
    connect: "To connect",
  },
  kickers: { resume: "Continue watching", live: "Live", video: "New video", idea: "An idea for you" },
  resume: "Resume",
  watch: "Watch",
  read: "Read",
  open: "Open",
  hold: (screen) => `Hold OK: ${screen}`,
  allNews: "all the news",
  connect: (name) => `Connect ${name}`,
  setup: (name) => `Set up ${name}`,
  silent: (name) => `${name} is not answering`,
  refused: (name) => `${name} refuses the connection`,
  loading: "One moment…",
  nothing: "Nothing to show for now",
  nothingText: "Your videos, your channels and the news will appear here.",
  connectText: "Connect a service to find your videos and channels here.",
  minutes: (n) => (n < 1 ? "just now" : `${n} min ago`),
  hours: (n) => `${n} h ago`,
  days: (n) => `${n} d ago`,
};

export default en;
