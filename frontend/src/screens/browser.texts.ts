import { pick } from "../registry";
import en from "./browser.en";
import fr, { type BrowserTexts } from "./browser.fr";

export const browserLanguages: Record<string, BrowserTexts> = { fr, en };

export const browserTextsFor = (language: string): BrowserTexts => pick("language", browserLanguages, language, "fr");

export type { BrowserTexts };
