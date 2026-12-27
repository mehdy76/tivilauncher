import type { AssistantCode } from "./assistant";

/** What to say when a question got no complete answer, and what to do. */
type Problem = { title: string; text: string };

const inSettings = "Sur le PC, ouvrez « Configurer TiviLauncher », partie « Voix et assistant ».";

/** The reference, like ../i18n/fr.ts. */
const fr = {
  title: "Assistant",
  empty: "Posez-moi une question",
  emptyText: "Par exemple :",
  examples: ["Quelle est la capitale de l’Australie ?", "Combien de temps pour cuire un œuf dur ?", "Mets le dernier Squeezie"],
  suggest: {
    news: "Quelles sont les infos du jour ?",
    weather: "Quel temps fera-t-il demain ?",
    channel: (name: string) => `Mets la dernière vidéo de ${name}`,
    stream: (name: string) => `Lance le direct de ${name}`,
    resume: (title: string) => `Reprends ${title}`,
  },
  ask: "Poser une question",
  watch: "Regarder",
  other: "Autre demande",
  thinking: "Je réfléchis…",
  position: (place: number, count: number) => `${place} sur ${count}`,
  notice: "Les réponses peuvent être fausses.",
  local: (model: string) => `Répond : ${model} (Ollama)`,
  claude: "Répond : Claude, par Internet",
  problems: {
    not_installed: () => ({
      title: "Ollama n’est pas installé",
      text: `Installez-le sur le PC depuis ollama.com, ou choisissez Claude. ${inSettings}`,
    }),
    not_running: () => ({
      title: "Ollama ne répond pas",
      text: "Lancez Ollama sur le PC, ou redémarrez le PC, puis reposez la question.",
    }),
    model_missing: (model: string, claude: boolean) => ({
      title: "Le modèle est absent",
      text: claude
        ? `Claude ne connaît pas le modèle « ${model} ». ${inSettings}`
        : `Sur le PC, lancez « ollama pull ${model} », puis reposez la question.`,
    }),
    key_missing: () => ({ title: "Il manque la clé Claude", text: `Saisissez-la. ${inSettings}` }),
    key_refused: () => ({ title: "La clé Claude est refusée", text: `Saisissez une clé valide. ${inSettings}` }),
    rate_limited: () => ({ title: "Trop de demandes", text: "Attendez une minute, puis reposez la question." }),
    quota: () => ({
      title: "Crédit ou plafond atteint",
      text: "Vérifiez le compte sur console.anthropic.com, ou choisissez le modèle du PC dans « Configurer TiviLauncher ».",
    }),
    offline: (_model: string, claude: boolean) => ({
      title: "Connexion impossible",
      text: claude
        ? "Vérifiez la connexion Internet du PC, puis reposez la question."
        : "L’ordinateur qui fait tourner Ollama ne répond pas. Allumez-le et vérifiez le réseau.",
    }),
    timeout: () => ({ title: "La réponse a trop tardé", text: "Reposez la question, plus courte si possible." }),
    refused: () => ({ title: "Pas de réponse à cette question", text: "L’assistant a refusé d’y répondre. Essayez autrement." }),
    failed: () => ({ title: "La réponse a échoué", text: "Reposez la question. Si cela continue, redémarrez le PC." }),
  } satisfies Record<Exclude<AssistantCode, "" | "ready">, (model: string, claude: boolean) => Problem>,
};

export type AssistantTexts = typeof fr;
export default fr;
