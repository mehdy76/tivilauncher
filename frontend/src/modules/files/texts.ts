import type { Messages } from "../../i18n";
import { pick } from "../../registry";
import en from "./en";
import fr, { type FilesTexts } from "./fr";

const filesLanguages: Record<string, FilesTexts> = { fr, en };

/** In the same language as t. */
export const filesTextsFor = ({ locale }: Pick<Messages, "locale">): FilesTexts => pick("language", filesLanguages, locale.slice(0, 2), "fr");
