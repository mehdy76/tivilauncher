import type { Failure } from "./link";
import type { MenuAction } from "./session.svelte";

const fr = {
  menu: {
    back: "Page précédente", forward: "Page suivante", reload: "Recharger", address: "Adresse ou recherche", keep: "Ajouter aux favoris",
    forget: "Retirer des favoris", pin: "Épingler à l’accueil", unpin: "Retirer de l’accueil", sites: "Favoris et pages récentes",
    article: "Lire l’article", zoom: "Zoom", pointer: "Pointeur", ads: "Bloquer les publicités ici", leave: "Fermer le navigateur",
  } satisfies Record<MenuAction, string>,
  on: "oui",
  off: "non",
  allOff: "désactivé dans les réglages",
  address: "Adresse d’un site ou recherche",
  field: "Texte",
  search: "Rechercher",
  sites: "Favoris et pages récentes",
  choice: "Choisir",
  close: "Fermer",
  accept: "OK",
  cancel: "Annuler",
  says: (host: string) => `${host} indique`,
  notes: {
    keep: "Ajouté aux favoris", forget: "Retiré des favoris", pin: "Épinglé à l’accueil", unpin: "Retiré de l’accueil",
    pointer: "Pointeur : les flèches le déplacent, OK clique", download: "Les téléchargements ne sont pas possibles ici",
    noArticle: "Pas d’article à lire sur cette page", feed: "Haut, Bas : autre vidéo · Droite : j’aime, commentaires · Retour : revenir à la vidéo",
  } as Record<string, string>,
  loading: "Chargement",
  retry: "Réessayer",
  goBack: "Retour",
  failures: {
    certificate: ["Ce site n’est pas sûr", (host) => `${host} ne prouve pas son identité : quelqu’un pourrait se faire passer pour lui. La page n’a pas été ouverte.`],
    offline: ["Pas de connexion à Internet", () => "Vérifiez le réseau du PC, puis réessayez."],
    notFound: ["Site introuvable", (host) => `Aucun site ne répond au nom de ${host}. Vérifiez l’adresse.`],
    unreachable: ["Le site ne répond pas", (host) => `${host} est peut-être en panne. Réessayez dans un moment.`],
    crashed: ["La page s’est arrêtée", () => "Elle demandait peut-être trop de mémoire. Vous pouvez la recharger."],
  } satisfies Record<Failure, [string, (host: string) => string]>,
};

const en: typeof fr = {
  menu: {
    back: "Previous page", forward: "Next page", reload: "Reload", address: "Address or search", keep: "Add to favourites",
    forget: "Remove from favourites", pin: "Pin to the home screen", unpin: "Remove from the home screen", sites: "Favourites and recent pages",
    article: "Read the article", zoom: "Zoom", pointer: "Pointer", ads: "Block advertisements here", leave: "Close the browser",
  },
  on: "yes",
  off: "no",
  allOff: "turned off in the settings",
  address: "Address of a site or search",
  field: "Text",
  search: "Search",
  sites: "Favourites and recent pages",
  choice: "Choose",
  close: "Close",
  accept: "OK",
  cancel: "Cancel",
  says: (host) => `${host} says`,
  notes: {
    keep: "Added to favourites", forget: "Removed from favourites", pin: "Pinned to the home screen", unpin: "Removed from the home screen",
    pointer: "Pointer: the arrows move it, OK clicks", download: "Downloads are not possible here",
    noArticle: "No article to read on this page", feed: "Up, Down: another video · Right: like, comments · Back: return to the video",
  },
  loading: "Loading",
  retry: "Try again",
  goBack: "Back",
  failures: {
    certificate: ["This site is not safe", (host) => `${host} does not prove who it is: somebody could be posing as it. The page was not opened.`],
    offline: ["No Internet connection", () => "Check the network of the PC, then try again."],
    notFound: ["Site not found", (host) => `No site answers to the name ${host}. Check the address.`],
    unreachable: ["The site does not answer", (host) => `${host} may be out of order. Try again in a moment.`],
    crashed: ["The page has stopped", () => "It may have needed too much memory. You can reload it."],
  },
};

export type Words = typeof fr;
export const wordsFor = (locale: string): Words => (locale.startsWith("en") ? en : fr);
