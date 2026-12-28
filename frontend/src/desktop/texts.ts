import { systemTexts, type Overrides } from "../system";
import { linux as enLinux } from "./en";
import { linux as frLinux, type DesktopMessages } from "./fr";

type Texts = DesktopMessages["config"];

const linux: Record<string, Overrides<Texts>> = { fr: frLinux, en: enLinux };

/** The texts of the settings in a language, for this system. */
export const configTexts = (texts: Texts, language: string): Texts => systemTexts(texts, linux[language] ?? frLinux);
