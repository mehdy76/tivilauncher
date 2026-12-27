import type { BrowserTexts } from "./browser.fr";

const en: BrowserTexts = {
  address: "Address or search",
  hint: "For example arte.tv, or what you are looking for.",
  nothing: "Nothing to open: write an address or a few words.",
  failed: "This page could not be opened.",
  unchanged: "This change could not be made.",
  engine: (name) => `Search with ${name}`,
  blocker: "Ads blocked",
  noBlocker: "Ads not blocked",
  sites: "Favourites",
  recent: "Recent pages",
  empty: "Your favourite sites will be here. In a page, hold OK to open the menu and add it.",
  pinned: "On the home screen",
  open: "Open",
  hold: "Hold OK: options",
  rename: "New name",
  renameHint: "The name shown in the favourites and on the home screen.",
  down: "Favourites",
  resume: "Resume",
  actions: {
    keep: "Add to favourites",
    pin: "Pin to the home screen",
    unpin: "Remove from the home screen",
    rename: "Rename",
    remove: "Delete",
  },
};

export default en;
