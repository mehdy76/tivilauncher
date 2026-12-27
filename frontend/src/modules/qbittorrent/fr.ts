/** The reference, like ../../i18n/fr.ts. \u00a0 keeps a number and its unit together. */
const fr = {
  units: ["Ko", "Mo", "Go", "To"],
  perSecond: (size: string) => `${size}/s`,
  percent: (n: number) => `${n}\u00a0%`,
  /** Of the time left, from the shortest. */
  soon: "moins d’une minute",
  minutes: (n: number) => `${n}\u00a0min`,
  hours: (hours: number, minutes: string) => `${hours}\u00a0h${minutes === "00" ? "" : `\u00a0${minutes}`}`,
  days: (days: number, hours: number) => `${days}\u00a0j${hours ? ` ${hours}\u00a0h` : ""}`,
  left: (time: string) => `reste ${time}`,
  endedAt: (time: string) => `à ${time}`,
  endedOn: (date: string) => `le ${date}`,
  nameless: "Sans nom",

  active: (n: number) => (n === 0 ? "Rien en cours" : `${n} en cours`),
  /** Alone, or after the ones in progress, which count them. */
  paused: (n: number) => `${n} en pause`,
  including: (paused: string) => `dont ${paused}`,
  filters: { all: "Tous", active: "En cours", finished: "Terminés", attention: "À surveiller" },
  nothingIn: {
    all: "Aucun téléchargement.",
    active: "Tout est terminé.",
    finished: "Rien n’est encore terminé.",
    attention: "Tout va bien, il n’y a plus rien à surveiller.",
  },
  filter: "Filtrer",
  details: "Détails",
  cut: (shown: number, total: string) => `Les ${shown} premiers sur ${total}`,

  states: {
    downloading: "Téléchargement",
    metadata: "Préparation",
    stalled: "En attente de sources",
    queued: "Dans la file",
    checking: "Vérification",
    moving: "Déplacement",
    paused: "En pause",
    seeding: "Terminé, en partage",
    done: "Terminé",
    error: "Erreur",
    missing: "Fichiers introuvables",
    unknown: "État inconnu",
  },
  /** What there is to know about them, in the details. */
  meanings: {
    metadata: "qBittorrent cherche la liste des fichiers auprès des autres.",
    stalled: "Personne n’envoie ces fichiers pour l’instant. Le téléchargement reprendra tout seul.",
    queued: "Il commencera dès qu’un autre sera terminé.",
    error: "qBittorrent s’est arrêté sur une erreur, souvent un disque plein. Faites de la place, puis réessayez.",
    missing: "Ils ont été déplacés ou effacés, ou leur disque est débranché. Rebranchez-le, puis réessayez.",
  } as Record<string, string>,
  gone: "Ce téléchargement n’est plus dans qBittorrent.",

  facts: {
    speed: "Vitesse",
    sending: "Vitesse d’envoi",
    left: "Temps restant",
    size: "Taille",
    sharers: "Partagé par",
    ratio: "Ratio de partage",
    origin: "Demandé par",
    added: "Ajouté",
    finished: "Terminé",
    folder: "Dossier",
  },
  sizes: (done: string, size: string) => `${done} sur ${size}`,
  /** Those who have it all, then those who are still downloading it. */
  sharers: (seeds: number, peers: number) => (seeds + peers === 0 ? "personne pour l’instant" : `${seeds} ${seeds > 1 ? "personnes" : "personne"}, ${peers} en partie`),

  actions: { pause: "Mettre en pause", resume: "Reprendre", stop: "Arrêter le partage", share: "Reprendre le partage", retry: "Réessayer", close: "Fermer" },
  working: { pause: "Mise en pause…", resume: "Reprise…", stop: "Arrêt du partage…", share: "Reprise du partage…", retry: "Nouvel essai…" },
  actionFailed: "qBittorrent n’a pas répondu. Appuyez sur OK pour réessayer.",
  actionIgnored: "Rien n’a changé dans qBittorrent. Appuyez sur OK pour réessayer.",

  stale: (time: string) => `qBittorrent ne répond plus, liste de ${time}`,
  staleUnknown: "qBittorrent ne répond plus, cette liste peut dater",
  setup: {
    title: "Vos téléchargements sur la TV",
    text: "Reliez qBittorrent pour voir ici ce qui se télécharge, où ça en est et quand ce sera prêt.",
    action: "Relier qBittorrent",
  },
  connecting: "Connexion à qBittorrent…",
  offline: {
    title: "qBittorrent ne répond pas",
    text: "Il est peut-être fermé, ou son PC est éteint. Nouvel essai automatique dans quelques secondes. Si son adresse a changé, corrigez-la.",
    action: "Modifier l’adresse",
  },
  refused: {
    title: "qBittorrent refuse le mot de passe",
    text: "L’identifiant ou le mot de passe a changé. Donnez les nouveaux pour retrouver vos téléchargements.",
    action: "Corriger",
  },
  banned: {
    title: "qBittorrent bloque ce PC",
    text: "Il y a eu trop de mots de passe refusés. Le blocage s’arrête tout seul, au bout d’une heure en général, et la liste reviendra ici.",
  },
  empty: {
    title: "Aucun téléchargement",
    text: "Ce que Sonarr, Radarr ou vous-même ajoutez à qBittorrent apparaît ici tout seul.",
  },

  card: {
    idle: "Aucun téléchargement en cours",
    offline: "qBittorrent ne répond pas",
    refused: "Mot de passe refusé",
    banned: "Bloqué par qBittorrent pour un moment",
    broken: (n: number) => (n === 1 ? "1 en erreur" : `${n} en erreur`),
  },

  form: {
    title: "Connexion à qBittorrent",
    address: "Adresse",
    user: "Identifiant",
    password: "Mot de passe",
    connect: "Relier",
    check: "Vérifier et enregistrer",
    forget: "Ne plus utiliser qBittorrent",
    edit: "Modifier",
    optional: "Facultatif",
    kept: "Inchangé",
    /** Of the password, once it is refused or the address is another one. */
    again: "À donner",
    elsewhere: "Le mot de passe enregistré ne sert qu’à l’ancienne adresse. Donnez celui de la nouvelle.",
    addressHint: "L’adresse de l’interface web de qBittorrent, par exemple 192.168.1.20:8080.",
    userHint: "Celui de l’interface web. Laissez vide s’il n’y en a pas.",
    passwordHint: "Seul le dernier caractère reste visible. Laissez vide s’il n’y en a pas.",
    help: {
      address: "« localhost » veut dire ce PC. Pour un autre, écrivez son adresse, puis le port de l’interface web.",
      user: "Seulement si l’interface web de qBittorrent en demande un. Sans rien, c’est « admin » qui accompagne le mot de passe.",
      password: "Celui de l’interface web de qBittorrent. Il est chiffré sur ce PC et n’est plus jamais affiché.",
      connect: "Essaie la connexion, et l’enregistre seulement si elle marche.",
      forget: "Oublie l’adresse et le mot de passe. Vos téléchargements continuent dans qBittorrent.",
    },
    tip: "Pas envie d’écrire à la télécommande ? Utilisez « Configurer TiviLauncher » sur le PC, ou un téléphone relié à la TV, qui écrit dans la ligne ouverte.",
    checking: "Connexion en cours…",
    results: {
      invalid: "Cette adresse n’est pas valable. Écrivez-la comme 192.168.1.20:8080. Hors de votre réseau, il faut https:// devant.",
      unreachable: "Rien ne répond à cette adresse. Ouvrez qBittorrent et activez « Interface utilisateur web » dans ses options, puis appuyez sur OK.",
      refused: "qBittorrent refuse cet identifiant ou ce mot de passe. Appuyez sur OK pour corriger le mot de passe.",
      banned: "Trop d’essais refusés : qBittorrent bloque ce PC, pour une heure en général. Appuyez sur Retour, et revenez plus tard.",
      other: "Quelque chose répond, mais ce n’est pas qBittorrent. Vérifiez surtout le nombre après les deux-points.",
      failed: "La connexion marche, mais elle n’a pas pu être enregistrée. Appuyez sur OK pour réessayer.",
      lost: "TiviLauncher n’a pas pu essayer la connexion. Appuyez sur OK pour réessayer.",
      kept: "qBittorrent n’a pas pu être oublié. Appuyez sur OK pour réessayer.",
    },
    confirm: {
      title: "Ne plus utiliser qBittorrent ici ?",
      text: "L’adresse et le mot de passe seront oubliés. Vos téléchargements ne sont pas touchés.",
      yes: "Ne plus utiliser",
    },
  },
  setting: {
    none: "Non relié",
    help: "Pour voir vos téléchargements sur la TV, les mettre en pause et les reprendre.",
    summary: "qBittorrent relié",
  },
  discover: { title: "Téléchargements", missing: "qBittorrent n’est pas relié" },
  /** What the assistant is told, and what it may be asked. */
  fact: "Téléchargements",
  suggestion: "Où en sont mes téléchargements ?",
};

export type QBittorrentTexts = typeof fr;

export default fr;
