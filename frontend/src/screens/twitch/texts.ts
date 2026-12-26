import { pick } from "../../registry";
import en from "./en";
import fr, { type TwitchTexts } from "./fr";

export const twitchLanguages: Record<string, TwitchTexts> = { fr, en };

export const twitchTextsFor = (language: string): TwitchTexts => pick("language", twitchLanguages, language, "fr");

export type { TwitchTexts };
