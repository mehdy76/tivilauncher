import type { Messages } from "../../i18n";
import { pick } from "../../registry";
import en from "./en";
import fr, { type GamesTexts } from "./fr";

const gamesLanguages: Record<string, GamesTexts> = { fr, en };

/** In the same language as t. */
export const gamesTextsFor = ({ locale }: Pick<Messages, "locale">): GamesTexts => pick("language", gamesLanguages, locale.slice(0, 2), "fr");
