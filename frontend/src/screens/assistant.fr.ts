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
  cloud: (name: string) => `Répond : ${name}, par Internet`,
  standIn: (name: string, model: string) => `${name} est indisponible ou sa limite est atteinte. Répond : ${model} (Ollama)`,
  problems: {
    not_installed: () => ({
      title: "Ollama n’est pas installé",
      text: `Installez-le sur le PC depuis ollama.com, ou choisissez Groq ou Claude. ${inSettings}`,
    }),
    not_running: () => ({
      title: "Ollama ne répond pas",
      text: "Lancez Ollama sur le PC, ou redémarrez le PC, puis reposez la question.",
    }),
    model_missing: (model: string, cloud: string) => ({
      title: "Le modèle est absent",
      text: cloud
        ? `${cloud} ne connaît pas le modèle « ${model} ». ${inSettings}`
        : `Sur le PC, lancez « ollama pull ${model} », puis reposez la question.`,
    }),
    key_missing: (_model: string, cloud: string) => ({ title: `Il manque la clé ${cloud}`, text: `Saisissez-la. ${inSettings}` }),
    key_refused: (_model: string, cloud: string) => ({ title: `La clé ${cloud} est refusée`, text: `Saisissez une clé valide. ${inSettings}` }),
    rate_limited: () => ({ title: "Trop de demandes", text: "Attendez une minute, puis reposez la question." }),
    quota: (_model: string, cloud: string) => ({
      title: cloud === "Groq" ? "Limite du jour atteinte" : "Crédit ou plafond atteint",
      text: cloud === "Groq"
        ? "Groq n’accepte plus de demandes pour l’instant. Réessayez plus tard, ou choisissez le modèle du PC dans « Configurer TiviLauncher »."
        : "Vérifiez le compte sur console.anthropic.com, ou choisissez le modèle du PC dans « Configurer TiviLauncher ».",
    }),
    offline: (_model: string, cloud: string) => ({
      title: "Connexion impossible",
      text: cloud
        ? "Vérifiez la connexion Internet du PC, puis reposez la question."
        : "L’ordinateur qui fait tourner Ollama ne répond pas. Allumez-le et vérifiez le réseau.",
    }),
    timeout: () => ({ title: "La réponse a trop tardé", text: "Reposez la question, plus courte si possible." }),
    refused: () => ({ title: "Pas de réponse à cette question", text: "L’assistant a refusé d’y répondre. Essayez autrement." }),
    failed: () => ({ title: "La réponse a échoué", text: "Reposez la question. Si cela continue, redémarrez le PC." }),
  } satisfies Record<Exclude<AssistantCode, "" | "ready">, (model: string, cloud: string) => Problem>,
};

export type AssistantTexts = typeof fr;
export default fr;
