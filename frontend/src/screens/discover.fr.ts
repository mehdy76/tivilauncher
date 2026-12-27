/** Words of the Discover tab, and of the tabs themselves. The shape every language must have. */
const fr = {
  tabs: { discover: "Discover", apps: "Applis" },
  rows: {
    hero: "À la une",
    resume: "Reprendre",
    live: "En direct sur Twitch",
    videos: "Vos abonnements YouTube",
    "video-ideas": "À découvrir sur YouTube",
    news: "Actualités",
    "item-ideas": "Suggestions Jellyfin",
    latest: "Derniers ajouts Jellyfin",
    connect: "À connecter",
  },
  /** Of those whose name is long, for a list. The icon of the service is next to it. */
  short: { live: "En direct", videos: "Abonnements", "video-ideas": "À découvrir", "item-ideas": "Suggestions", latest: "Derniers ajouts" },
  /** Above the title at the top of the page. */
  kickers: { resume: "À reprendre", live: "En direct", video: "Nouvelle vidéo", idea: "Une idée pour vous" },
  resume: "Reprendre",
  watch: "Regarder",
  read: "Lire",
  open: "Ouvrir",
  /** On the name of a row. */
  choose: "Choisir",
  /** Next to what OK does. */
  hold: (screen: string) => `Maintenir OK : ${screen}`,
  allNews: "toutes les actualités",
  connect: (name: string) => `Connecter ${name}`,
  setup: (name: string) => `Configurer ${name}`,
  silent: (name: string) => `${name} ne répond pas`,
  refused: (name: string) => `${name} refuse la connexion`,
  loading: "Un instant…",
  /** In the settings, of a row that has nothing to show for now. */
  missing: (name: string) => `${name} n’est pas relié`,
  noFeeds: "Aucune source d’actualités n’est choisie",
  allOff: "Discover est vide",
  allOffText: "Toutes ses rangées sont masquées. Pour en afficher, ouvrez le menu, puis Réglages › Accueil et applications › Contenu de Discover.",
  nothing: "Rien à montrer pour l’instant",
  nothingText: "Vos vidéos, vos chaînes et l’actualité apparaîtront ici.",
  connectText: "Connectez un service pour retrouver ici vos vidéos et vos chaînes.",
  minutes: (n: number) => (n < 1 ? "à l’instant" : `il y a ${n} min`),
  hours: (n: number) => `il y a ${n} h`,
  days: (n: number) => `il y a ${n} j`,
};

export type DiscoverTexts = typeof fr;
export default fr;
