import { pick } from "../registry";
import en from "./connections.en";
import fr, { type ConnectionsTexts } from "./connections.fr";

export const connectionsLanguages: Record<string, ConnectionsTexts> = { fr, en };

export const connectionsTextsFor = (language: string): ConnectionsTexts => pick("language", connectionsLanguages, language, "fr");

export type { ConnectionsTexts };
