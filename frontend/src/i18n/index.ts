import { pick } from "../registry";
import { systemTexts, type Overrides } from "../system";
import en, { linux as enLinux } from "./en";
import fr, { linux as frLinux, type Messages } from "./fr";

/** To add a language: create its file, then list it here. */
export const languages: Record<string, Messages> = { fr, en };

const linux: Record<string, Overrides<Messages>> = { fr: frLinux, en: enLinux };

export const messagesFor = (language: string): Messages => systemTexts(pick("language", languages, language, "fr"), linux[language] ?? frLinux);

export type { Messages };
