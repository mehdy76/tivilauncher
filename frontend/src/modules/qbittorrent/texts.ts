import type { Messages } from "../../i18n";
import { pick } from "../../registry";
import en from "./en";
import fr, { type QBittorrentTexts } from "./fr";

const qbittorrentLanguages: Record<string, QBittorrentTexts> = { fr, en };

/** In the same language as t. */
export const qbittorrentTextsFor = ({ locale }: Pick<Messages, "locale">): QBittorrentTexts => pick("language", qbittorrentLanguages, locale.slice(0, 2), "fr");
