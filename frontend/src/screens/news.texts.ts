import { pick } from "../registry";
import en from "./news.en";
import fr, { type NewsTexts } from "./news.fr";

export const newsLanguages: Record<string, NewsTexts> = { fr, en };

export const newsTextsFor = (language: string): NewsTexts => pick("language", newsLanguages, language, "fr");

export type { NewsTexts };
