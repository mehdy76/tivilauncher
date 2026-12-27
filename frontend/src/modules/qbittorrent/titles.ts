/** What a file is about, taken out of the name that its author gave it. */
export interface Title {
  /** Never empty. */
  title: string;
  /** "4K", "1080p" or "". */
  quality: string;
}

const extension = /\.(mkv|mp4|avi|m4v|ts|wmv|iso|zip|rar|7z|epub|pdf|mp3|flac|torrent)$/i;
/** The site or the group that comes first: "[Group] ", "www.site.com - ". */
const label = /^\s*(\[[^\]]*\]|www\.[\w-]+\.\w+(?=\s+-\s))[\s._-]*/i;
/** Initials keep their dots: S.W.A.T., S.H.I.E.L.D. */
const initials = /(?<![A-Za-z])(?:[A-Z]\.){2,}/g;
const kept = "\u0001";

const season = new RegExp(
  "(?<![a-z0-9])(?:" + [
    /s(?<s>\d{1,2}) ?e(?<e>\d{1,4})(?:(?: ?-? ?e|-)(?<last>\d{1,4}))?/,
    /(?<s2>\d{1,2})x(?<e2>\d{2,3})/,
    /(?:s|(?:saison|season) )(?<only>\d{1,2})(?: ?- ?s?(?<until>\d{1,2}))?/,
  ].map(({ source }) => source).join("|") + ")(?![a-z0-9])",
  "i",
);
const resolution = /(?<![a-z0-9])(?:(2160|1440|1080|720|576|480)[pi]|(4k|uhd))(?![a-z0-9])/i;
/** Signs that the title is over. Words that a title may hold need one of the others first. */
const technical = /(?<![a-z0-9])(?:(?:2160|1440|1080|720|576|480)[pi]|4k|uhd|web-?dl|web-?rip|blu-?ray|bd-?rip|br-?rip|hd-?tv|dvd-?rip|hd-?rip|remux|[xh][ .]?26[45]|hevc|xvid|vostfr|truefrench|vff|vfq|vf2|hdr10?|multi)(?![a-z0-9])/i;
const year = /(?<![a-z0-9])(19\d{2}|20\d{2})(?![a-z0-9])/gi;
/** A daily programme: 2026 11 05. */
const day = /(?<![a-z0-9])(20\d{2})[ -](0[1-9]|1[0-2])[ -](0[1-9]|[12]\d|3[01])(?![a-z0-9])/;

const two = (n: string) => n.padStart(2, "0");

function qualityOf(text: string): string {
  const found = resolution.exec(text);
  if (!found) return "";
  return found[2] || found[1] === "2160" ? "4K" : `${found[1]}p`;
}

/** "S03E01", "S03E01-E02", "S03" or "S01-S05". */
function numberOf(found: RegExpExecArray | null): string {
  const { s, e, last, s2, e2, only, until } = found?.groups ?? {};
  if (s && e) return `S${two(s)}E${two(e)}${last ? `-E${two(last)}` : ""}`;
  if (s2 && e2) return `S${two(s2)}E${two(e2)}`;
  return only ? `S${two(only)}${until ? `-S${two(until)}` : ""}` : "";
}

/** Dots and underscores that stand for spaces. The dots of 24.04 do not. */
function spaced(name: string, numbers: boolean): string {
  const dots = numbers ? /\./g : /(?<!\d)\.|\.(?!\d)/g;
  const text = name.replace(initials, (letters) => `${letters.replaceAll(".", kept)} `).replaceAll("_", " ");
  // With spaces already, a dot is one of the title: Mr. Robot.
  return (/\w \w/.test(name) ? text : text.replace(dots, " ")).replaceAll(kept, ".").replace(/\s+/g, " ").trim();
}

/** The last dot of initials is part of them. */
const tidy = (text: string) => text.replace(/((?:\.[A-Z]\.)?)[\s([{._-]*$/, "$1").replace(/^[\s)\]}._-]+/, "").replace(/\s+/g, " ").trim();
const capital = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);

/**
 * "The.Bear.S03E01.1080p.WEB.H264-GRP" is "The Bear S03E01", in 1080p. What is
 * not understood is given as it is, or as nameless when there is nothing.
 */
export function titleOf(raw: string, nameless: string, now = new Date()): Title {
  const whole = raw.trim();
  if (!whole) return { title: nameless, quality: "" };
  let name = whole.replace(extension, "");
  name = name.replace(label, "") || name;
  const text = spaced(name, true);
  const quality = qualityOf(text);
  const daily = day.exec(text);
  const episode = daily ? null : season.exec(text);
  const over = technical.exec(text)?.index ?? text.length;
  // The last one before the rest: Blade Runner 2049 is from 2017. The first word is a title: 1917.
  const dated = [...text.matchAll(year)].filter(({ index, 0: found }) => index > 0 && index < Math.min(over, episode?.index ?? Infinity) && Number(found) <= now.getFullYear() + 1).at(-1);
  const ends = [daily?.index, episode?.index, dated?.index, over < text.length ? over : undefined].filter((end) => end !== undefined);
  if (ends.length === 0) return { title: tidy(spaced(name, false)) || whole, quality };
  const words = tidy(text.slice(0, Math.min(...ends)));
  if (!words) return { title: whole, quality };
  const more = [dated && !daily ? `(${dated[0]})` : "", daily ? `${daily[1]}-${daily[2]}-${daily[3]}` : numberOf(episode)];
  return { title: [capital(words), ...more].filter(Boolean).join(" "), quality };
}
