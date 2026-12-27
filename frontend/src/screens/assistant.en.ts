import type { AssistantTexts } from "./assistant.fr";

const inSettings = "On the PC, open \"Configure TiviLauncher\", \"Voice and assistant\".";

const en: AssistantTexts = {
  title: "Assistant",
  empty: "Ask me a question",
  emptyText: "For example:",
  examples: ["What is the capital of Australia?", "How long does a hard-boiled egg take?", "Play the film Dune"],
  suggest: {
    news: "What is in the news today?",
    channel: (name: string) => `Play the latest video of ${name}`,
    stream: (name: string) => `Play the stream of ${name}`,
    resume: (title: string) => `Resume ${title}`,
  },
  ask: "Ask a question",
  watch: "Watch",
  other: "New request",
  thinking: "Thinking…",
  position: (place, count) => `${place} of ${count}`,
  notice: "Answers can be wrong.",
  local: (model) => `Answered by ${model} (Ollama)`,
  cloud: (name) => `Answered by ${name}, over the Internet`,
  standIn: (name, model) => `${name} is unavailable or its limit is reached. Answered by ${model} (Ollama)`,
  problems: {
    not_installed: () => ({
      title: "Ollama is not installed",
      text: `Install it on the PC from ollama.com, or choose Groq or Claude. ${inSettings}`,
    }),
    not_running: () => ({ title: "Ollama does not answer", text: "Start Ollama on the PC, or restart the PC, then ask again." }),
    model_missing: (model, cloud) => ({
      title: "The model is missing",
      text: cloud
        ? `${cloud} does not know the model "${model}". ${inSettings}`
        : `On the PC, run "ollama pull ${model}", then ask again.`,
    }),
    key_missing: (_model, cloud) => ({ title: `The ${cloud} key is missing`, text: `Enter it. ${inSettings}` }),
    key_refused: (_model, cloud) => ({ title: `The ${cloud} key is refused`, text: `Enter a valid key. ${inSettings}` }),
    rate_limited: () => ({ title: "Too many requests", text: "Wait a minute, then ask again." }),
    quota: (_model, cloud) => ({
      title: cloud === "Groq" ? "Limit of the day reached" : "Credit or limit reached",
      text: cloud === "Groq"
        ? "Groq takes no more requests for now. Try later, or choose the model of the PC in \"Configure TiviLauncher\"."
        : "Check the account on console.anthropic.com, or choose the model of the PC in \"Configure TiviLauncher\".",
    }),
    offline: (_model, cloud) => ({
      title: "No connection",
      text: cloud
        ? "Check the Internet connection of the PC, then ask again."
        : "The computer that runs Ollama does not answer. Turn it on and check the network.",
    }),
    timeout: () => ({ title: "The answer took too long", text: "Ask again, with a shorter question if possible." }),
    refused: () => ({ title: "No answer to this question", text: "The assistant declined to answer. Try other words." }),
    failed: () => ({ title: "The answer failed", text: "Ask again. If it goes on, restart the PC." }),
  },
};

export default en;
