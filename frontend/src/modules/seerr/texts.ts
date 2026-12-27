import type { Messages } from "../../i18n";
import { pick } from "../../registry";
import en from "./en";
import fr, { type SeerrTexts } from "./fr";

const seerrLanguages: Record<string, SeerrTexts> = { fr, en };

/** In the same language as t. */
export const seerrTextsFor = ({ locale }: Pick<Messages, "locale">): SeerrTexts => pick("language", seerrLanguages, locale.slice(0, 2), "fr");
