import { pick } from "../registry";
import en from "./photos.en";
import fr, { type PhotoTexts } from "./photos.fr";

export const photoLanguages: Record<string, PhotoTexts> = { fr, en };

export const photoTextsFor = (language: string): PhotoTexts => pick("language", photoLanguages, language, "fr");

export type { PhotoTexts };
