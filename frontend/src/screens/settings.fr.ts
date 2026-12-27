/** What the settings say besides the names of the options, which are in i18n. */
const fr = {
  /** The first level, that the settings window of the PC names the same way. */
  names: {
    look: "Apparence et langue",
    home: "Accueil et applications",
    services: "Comptes et services",
    voice: "Voix et assistant",
    web: "Actualités et navigateur",
    remote: "Télécommande et clavier",
    system: "Système",
  },
  /** Headings, in the menus that have several. */
  groups: {
    saver: "Écran de veille",
    youtube: "YouTube",
    twitch: "Twitch",
    jellyfin: "Jellyfin",
    assistant: "Assistant",
    voice: "Voix",
    news: "Actualités",
    browser: "Navigateur",
  },
  /** What each option does, in one or two lines. */
  help: {
    theme: "Les couleurs et les formes de toute l’interface.",
    layout: "La façon dont l’accueil montre vos applications.",
    language: "La langue des menus et de l’assistant.",
    apps: "Choisir les applications qui se montrent sur l’accueil. Aucune n’est désinstallée.",
    city: "Pour la météo de l’accueil et celle de l’écran Météo.",
    youtube: "Montre sur la TV les vidéos de vos abonnements.",
    twitch: "Montre sur la TV les chaînes que vous suivez.",
    chat: "Montre aussi le chat quand un direct s’ouvre. Il se masque à tout moment dans le lecteur.",
    streams: "La langue des chaînes que Twitch vous propose en dehors de celles que vous suivez.",
    server: "L’adresse que vous ouvrez dans un navigateur pour voir vos films et séries.",
    jellyfin: "Montre sur la TV ce que vous avez commencé et les nouveautés de votre serveur.",
    engine: "Ce qui répond aux questions posées avec le micro : ce PC, ou un service sur Internet.",
    model: "Plus il est grand, mieux il comprend, et plus il est lent ou cher.",
    voice: "Celle qui lit les réponses de l’assistant. Elle dit une phrase quand vous la choisissez.",
    recognition: "Ce qui comprend le micro. Automatique choisit selon la puissance du PC.",
    feeds: "Choisir les journaux et les sites dont l’écran Actualités montre les articles.",
    phone: "Votre téléphone sert de télécommande, de clavier et de micro.",
    keyboard: "L’ordre des lettres du clavier qui s’affiche pour écrire avec la télécommande.",
    update: "TiviLauncher cherche seul les nouvelles versions, et les installe quand la TV ne sert pas.",
    stats: "Ce que fait le PC : processeur, mémoire, réseau, disques et programmes ouverts.",
  },
  /** What a value means, where its name is not enough. */
  values: {
    columns: "Une grande colonne par application. Celle qui est choisie s’ouvre et montre son contenu.",
    shelf: "Les applications sur une ligne, en bas, et le contenu de celle qui est choisie au-dessus.",
    ollama: "Gratuit et privé : rien ne quitte le PC.",
    claude: "Répond mieux, mais il faut une clé à saisir sur le PC, et chaque question est payante.",
    azerty: "Comme sur un clavier français", qwerty: "Comme sur un clavier anglais", abc: "Dans l’ordre de l’alphabet",
    auto: "Selon la puissance du PC", fast: "Répond le plus vite, même sur un petit PC", accurate: "Comprend mieux les noms et les titres, mais demande un PC puissant",
    off: "Les réponses s’affichent sans être lues",
  } as Record<string, string>,
  /** Why something cannot be used, and what to do. */
  reasons: {
    youtube: "Pas encore configuré. Sur le PC, ouvrez « Configurer TiviLauncher » et saisissez votre identifiant Google.",
    twitch: "Pas encore configuré. Sur le PC, ouvrez « Configurer TiviLauncher » et saisissez votre identifiant Twitch.",
    jellyfin: "Indiquez d’abord l’adresse de votre serveur, juste au-dessus.",
    refused: "Le service refuse l’identifiant de TiviLauncher. Vérifiez-le sur le PC, dans « Configurer TiviLauncher ».",
    offline: "Le service ne répond pas pour le moment. Un nouvel essai se fait tout seul.",
    voiceLanguage: "Les voix ne parlent que français. L’interface est dans une autre langue.",
    voiceMissing: "Aucune voix n’est installée. Relancez l’installeur de TiviLauncher sur le PC pour les ajouter.",
    models: "Aucun modèle trouvé. Vérifiez sur le PC qu’Ollama est installé et lancé.",
    oneModel: "C’est le seul modèle présent. D’autres s’ajoutent sur le PC, dans « Configurer TiviLauncher ».",
    updateOffline: "Impossible de chercher une nouvelle version. Vérifiez la connexion à Internet.",
    updateFailed: "La nouvelle version n’a pas démarré : l’ancienne est revenue. Vous pouvez réessayer.",
    lastApp: "Une application au moins doit rester affichée.",
    failed: "Ce réglage n’a pas pu être changé. Réessayez.",
  },
  states: { loading: "Connexion…", offline: "Connecté, ne répond pas", refused: "Refusé" },
  summary: {
    apps: (n: number) => (n === 1 ? "1 application" : `${n} applications`),
    city: (name: string) => `Météo : ${name}`,
    noCity: "Météo : ville à choisir",
    accounts: (names: string, n: number) => `${names} ${n === 1 ? "connecté" : "connectés"}`,
    noAccount: "Aucun compte connecté",
    silent: "Sans voix",
    feeds: (n: number) => (n === 0 ? "Aucune source d’actualités" : n === 1 ? "1 source d’actualités" : `${n} sources d’actualités`),
    phone: (on: boolean): string => (on ? "Téléphone activé" : "Téléphone désactivé"),
    keyboard: (name: string) => `Clavier ${name}`,
    version: (state: string) => `Version ${state}`,
  },
  saving: "Enregistrement…",
  signOut: {
    title: (service: string) => `Se déconnecter de ${service} ?`,
    text: "Ses vidéos ne se montreront plus sur la TV. Pour revenir, il faudra vous connecter à nouveau avec votre téléphone.",
  },
  forgetPhones: {
    title: "Déconnecter tous les téléphones ?",
    text: "Ils ne commanderont plus la TV. Pour revenir, il faudra scanner à nouveau le code.",
    yes: "Déconnecter",
  },
  removeFeed: {
    title: (name: string) => `Retirer « ${name} » ?`,
    text: "Ses articles ne se montreront plus. Pour revenir, il faudra saisir à nouveau son adresse.",
    yes: "Retirer",
  },
};

export type SettingsWords = typeof fr;
export default fr;
