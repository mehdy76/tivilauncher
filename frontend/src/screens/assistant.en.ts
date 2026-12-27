import type { AssistantTexts } from "./assistant.fr";

const inSettings = "On the PC, open \"Configure TiviLauncher\", \"Voice and assistant\".";

const en: AssistantTexts = {
  title: "Assistant",
  empty: "Ask me a question",
  emptyText: "For example:",
  examples: ["What is the capital of Australia?", "How long does a hard-boiled egg take?", "Play the film Dune"],
  suggest: {
    news: "What is in the news today?",
    weather: "What will the weather be like tomorrow?",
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
  claude: "Answered by Claude, over the Internet",
  problems: {
    not_installed: () => ({
      title: "Ollama is not installed",
      text: `Install it on the PC from ollama.com, or choose Claude. ${inSettings}`,
    }),
    not_running: () => ({ title: "Ollama does not answer", text: "Start Ollama on the PC, or restart the PC, then ask again." }),
    model_missing: (model, claude) => ({
      title: "The model is missing",
      text: claude
        ? `Claude does not know the model "${model}". ${inSettings}`
        : `On the PC, run "ollama pull ${model}", then ask again.`,
    }),
    key_missing: () => ({ title: "The Claude key is missing", text: `Enter it. ${inSettings}` }),
    key_refused: () => ({ title: "The Claude key is refused", text: `Enter a valid key. ${inSettings}` }),
    rate_limited: () => ({ title: "Too many requests", text: "Wait a minute, then ask again." }),
    quota: () => ({
      title: "Credit or limit reached",
      text: "Check the account on console.anthropic.com, or choose the model of the PC in \"Configure TiviLauncher\".",
    }),
    offline: (_model, claude) => ({
      title: "No connection",
      text: claude
        ? "Check the Internet connection of the PC, then ask again."
        : "The computer that runs Ollama does not answer. Turn it on and check the network.",
    }),
    timeout: () => ({ title: "The answer took too long", text: "Ask again, with a shorter question if possible." }),
    refused: () => ({ title: "No answer to this question", text: "The assistant declined to answer. Try other words." }),
    failed: () => ({ title: "The answer failed", text: "Ask again. If it goes on, restart the PC." }),
  },
};

export default en;
