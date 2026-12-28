import { pick } from "../registry";
import { systemTexts, type Overrides } from "../system";
import en, { linux as enLinux } from "./photos.en";
import fr, { linux as frLinux, type PhotoTexts } from "./photos.fr";

export const photoLanguages: Record<string, PhotoTexts> = { fr, en };

const linux: Record<string, Overrides<PhotoTexts>> = { fr: frLinux, en: enLinux };

export const photoTextsFor = (language: string): PhotoTexts => systemTexts(pick("language", photoLanguages, language, "fr"), linux[language] ?? frLinux);

export type { PhotoTexts };
