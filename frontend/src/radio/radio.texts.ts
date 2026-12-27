import { pick } from "../registry";
import en from "./radio.en";
import fr, { type RadioTexts } from "./radio.fr";

export const radioLanguages: Record<string, RadioTexts> = { fr, en };

export const radioTextsFor = (language: string): RadioTexts => pick("language", radioLanguages, language, "fr");

export type { RadioTexts };
