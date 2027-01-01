import type { Messages } from "../../i18n";
import { pick } from "../../registry";
import en from "./en";
import fr, { type TeslaTexts } from "./fr";

const teslaLanguages: Record<string, TeslaTexts> = { fr, en };

/** In the same language as t. */
export const teslaTextsFor = ({ locale }: Pick<Messages, "locale">): TeslaTexts => pick("language", teslaLanguages, locale.slice(0, 2), "fr");
