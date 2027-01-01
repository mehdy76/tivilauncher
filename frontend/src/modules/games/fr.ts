/** The reference, like ../../i18n/fr.ts. */
const fr = {
  title: "Jeux",
  names: { snake: "Serpent", pong: "Pong", bricks: "Casse-briques", blocks: "Blocs", numbers: "2048" },
  players: { snake: "1 à 4 joueurs", pong: "1 à 4 joueurs", bricks: "1 joueur", blocks: "1 joueur", numbers: "1 joueur" },
  how: {
    snake: "Les flèches tournent. Mangez les pastilles, sans toucher un serpent.",
    pong: "Haut et bas déplacent la raquette. Le premier à 7 points gagne.",
    bricks: "Gauche et droite déplacent la raquette. Cassez tout le mur.",
    blocks: "Gauche et droite déplacent, haut tourne, OK fait tomber. Remplissez des lignes.",
    numbers: "Les flèches font glisser les cases. Deux nombres pareils s’ajoutent.",
  },
  phone: {
    add: "Jouer avec un téléphone",
    none: "À plusieurs, chacun le sien",
    help: "OK montre comment ajouter un téléphone. Sur sa télécommande, touchez ensuite « Jeux ».",
    ready: (n: number) => (n > 1 ? `${n} téléphones prêts à jouer` : "1 téléphone prêt à jouer"),
  },
  best: (n: string) => `Record : ${n}`,
  score: "Score",
  lives: "Vies",
  level: "Niveau",
  record: "Record",
  player: (n: number) => `Joueur ${n}`,
  team: (names: string) => `Équipe ${names}`,
  computer: "La TV",
  and: " et ",
  lobby: {
    title: "Qui joue ?",
    text: "Pour jouer aussi, ouvrez « Jeux » sur la télécommande d’un autre téléphone.",
    alone: "Un autre téléphone peut encore se joindre à vous.",
    start: "Commencer",
  },
  paused: { title: "Pause", resume: "Reprendre", leave: "Autres jeux" },
  over: {
    title: "Partie terminée",
    record: "Nouveau record !",
    won: "Gagné !",
    lost: "La TV a gagné",
    draw: "Égalité",
    wins: (who: string) => `${who} gagne !`,
    win: (names: string) => `L’équipe ${names} gagne !`,
    score: (n: string) => `Score : ${n}`,
    again: "Rejouer",
  },
};

export default fr;
export type GamesTexts = typeof fr;
