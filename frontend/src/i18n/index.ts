import { pick } from "../registry";
import en from "./en";
import fr, { type Messages } from "./fr";

/** To add a language: create its file, then list it here. */
export const languages: Record<string, Messages> = { fr, en };

export const messagesFor = (language: string): Messages => pick("language", languages, language, "fr");

export type { Messages };
