import { language, words } from "./words.js";

const text = words.tv;
const number = (value, digits = 0) => new Intl.NumberFormat(language, { maximumFractionDigits: digits }).format(value);

export const many = (value) => new Intl.NumberFormat(language, { notation: "compact", maximumFractionDigits: 1 }).format(value);
export const percent = (share) => text.percent(share < 1 ? Math.min(99, Math.floor(share * 100)) : 100);

/** Three digits at most. */
export function size(bytes, step = 1000) {
  let [value, unit] = [Math.max(0, bytes || 0) / step, 0];
  while (value >= 999.5 && unit < text.units.length - 1) [value, unit] = [value / step, unit + 1];
  return `${number(value, unit > 0 && value < 99.95 ? 1 : 0)}\u00a0${text.units[unit]}`;
}
export const speed = (bytes) => text.perSecond(size(bytes));

export const duration = (minutes) => (minutes < 60 ? text.minutes(minutes) : text.hours(Math.floor(minutes / 60), String(minutes % 60).padStart(2, "0")));

/** Empty when nobody knows, or when it is too far to mean anything. */
export function left(seconds) {
  if (seconds === null || !(seconds >= 0) || seconds > 60 * 86_400) return "";
  if (seconds < 60) return text.soon;
  const minutes = Math.round(seconds / 60);
  if (minutes < 1440) return text.left(duration(minutes));
  return text.left(text.days(Math.round(minutes / 1440)));
}

/** Of 2026-12-27, which is a day and not a moment. */
export const date = (day) => day && new Date(`${day}T12:00:00`).toLocaleDateString(language, { day: "numeric", month: "long", year: "numeric" });
export const score = (value) => new Intl.NumberFormat(language, { minimumFractionDigits: 1, maximumFractionDigits: 1 }).format(value);

/** Of a video: 21:24 or 1:02:03. */
export function clock(seconds) {
  const parts = [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60];
  const shown = parts[0] ? parts : parts.slice(1);
  return shown.map((part, i) => (i ? String(part).padStart(2, "0") : part)).join(":");
}

const over = /(?<![a-z0-9])(?:(?:2160|1440|1080|720|576|480)[pi]|4k|uhd|web-?dl|web-?rip|web|blu-?ray|bd-?rip|br-?rip|hd-?tv|dvd-?rip|hd-?rip|remux|[xh][ .]?26[45]|hevc|xvid|vostfr|truefrench|vff|vfq|multi)(?![a-z0-9])/i;
const episode = /(?<![a-z0-9])s(\d{1,2})(?: ?e(\d{1,4}))?(?![a-z0-9])/i;

/**
 * "The.Bear.S03E01.1080p.WEB-GRP" is "The Bear", and "S3 É1". The TV understands more
 * names, in titles.ts: here a name that is not understood stays as it is.
 */
export function release(raw) {
  const plain = raw.replace(/\.(mkv|mp4|avi|iso|zip|rar)$/i, "").replace(/^\s*\[[^\]]*\]\s*/, "");
  const name = / /.test(plain) ? plain : plain.replace(/[._]+/g, " ");
  const found = episode.exec(name);
  const year = [...name.matchAll(/(?<!\d)(?:19|20)\d{2}(?!\d)/g)].filter(({ index }) => index > 0).at(-1);
  const technical = over.exec(name)?.index;
  // A year alone may belong to the title.
  const ends = [found?.index, technical, technical === undefined ? undefined : year?.index].filter((end) => end > 0);
  const title = ends.length ? name.slice(0, Math.min(...ends)).replace(/[\s([{-]+$/, "") : "";
  return {
    title: title || raw,
    more: found ? text.episode(Number(found[1]), Number(found[2] ?? 0)) : "",
  };
}

const since = new Intl.RelativeTimeFormat(language, { numeric: "auto", style: "short" });
/** How long ago, or nothing when nobody knows. */
export function ago(moment, now = Date.now()) {
  const minutes = Math.round((now - Date.parse(moment)) / 60_000);
  if (!(minutes >= -60)) return "";
  if (minutes < 60) return since.format(-Math.max(0, minutes), "minute");
  return minutes < 1440 ? since.format(-Math.round(minutes / 60), "hour") : since.format(-Math.round(minutes / 1440), "day");
}
