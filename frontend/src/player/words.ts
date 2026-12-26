// What the player says and the messages of the launcher do not have.
const fr = { videoEnded: "La vidéo est terminée.", close: "Fermer" };
const en: typeof fr = { videoEnded: "The video has ended.", close: "Close" };

export const wordsFor = (locale: string) => (locale.startsWith("fr") ? fr : en);
