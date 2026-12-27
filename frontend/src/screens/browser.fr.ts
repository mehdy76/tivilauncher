/** The reference texts of the browser on the home screen: every language has the same ones. */
const fr = {
  address: "Adresse ou recherche",
  hint: "Par exemple arte.tv, ou ce que vous cherchez.",
  nothing: "Rien à ouvrir : écrivez une adresse ou quelques mots.",
  failed: "Cette page n’a pas pu être ouverte.",
  unchanged: "Ce changement n’a pas pu se faire.",
  engine: (name: string) => `Recherche avec ${name}`,
  blocker: "Publicités bloquées",
  noBlocker: "Publicités non bloquées",
  sites: "Favoris",
  recent: "Pages récentes",
  empty: "Vos sites préférés se rangeront ici. Dans une page, gardez OK appuyé pour ouvrir le menu et l’ajouter.",
  pinned: "Sur l’accueil",
  open: "Ouvrir",
  hold: "Garder OK : options",
  rename: "Nouveau nom",
  renameHint: "Le nom qui s’affiche dans les favoris et sur l’accueil.",
  down: "Favoris",
  resume: "Reprendre",
  actions: {
    keep: "Ajouter aux favoris",
    pin: "Épingler à l’accueil",
    unpin: "Retirer de l’accueil",
    rename: "Renommer",
    remove: "Supprimer",
  },
};

export type BrowserTexts = typeof fr;
export default fr;
