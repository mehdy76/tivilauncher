/** The reference texts of the radio: every language has the same ones. */
const fr = {
  title: "Radio",
  listening: (name: string) => `En écoute : ${name}`,
  loading: (name: string) => `${name} : connexion…`,
  retrying: (name: string) => `${name} ne répond pas, nouvel essai…`,
  offline: (name: string) => `${name} : pas d’accès à Internet, reprise dès son retour`,
  held: (name: string) => `${name} : en pause`,
  choose: "Choisissez une station",
  playing: "En écoute",
  connecting: "Connexion…",
  failing: "Ne répond pas",
  waiting: "Hors ligne",
  paused: "En pause",
  hint: "OK : écouter ou arrêter · Maintenir OK : favori",
  favourite: "Favori",
};

export type RadioTexts = typeof fr;
export default fr;
