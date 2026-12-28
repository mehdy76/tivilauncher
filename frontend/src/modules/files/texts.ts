import type { Messages } from "../../i18n";
import { pick } from "../../registry";
import { systemTexts, type Overrides } from "../../system";
import en, { linux as enLinux } from "./en";
import fr, { linux as frLinux, type FilesTexts } from "./fr";

const filesLanguages: Record<string, FilesTexts> = { fr, en };

/** In the same language as t. */
const linux: Record<string, Overrides<FilesTexts>> = { fr: frLinux, en: enLinux };

export const filesTextsFor = ({ locale }: Pick<Messages, "locale">): FilesTexts => {
  const language = locale.slice(0, 2);
  return systemTexts(pick("language", filesLanguages, language, "fr"), linux[language] ?? frLinux);
};
