import { pick } from "../registry";
import { systemTexts, type Overrides } from "../system";
import en, { linux as enLinux } from "./connections.en";
import fr, { linux as frLinux, type ConnectionsTexts } from "./connections.fr";

export const connectionsLanguages: Record<string, ConnectionsTexts> = { fr, en };

const linux: Record<string, Overrides<ConnectionsTexts>> = { fr: frLinux, en: enLinux };

export const connectionsTextsFor = (language: string): ConnectionsTexts =>
  systemTexts(pick("language", connectionsLanguages, language, "fr"), linux[language] ?? frLinux);

export type { ConnectionsTexts };
