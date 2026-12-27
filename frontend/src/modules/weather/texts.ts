import type { Messages } from "../../i18n";
import { pick } from "../../registry";
import en from "./en";
import fr, { type WeatherTexts } from "./fr";

const weatherLanguages: Record<string, WeatherTexts> = { fr, en };

/** In the same language as t. */
export const weatherTextsFor = ({ locale }: Pick<Messages, "locale">): WeatherTexts => pick("language", weatherLanguages, locale.slice(0, 2), "fr");
