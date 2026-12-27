import type { Messages } from "../../i18n";
import { qbittorrentTextsFor } from "./texts";

/** Three digits at most, which is all that can be read in passing. */
export function sizeText(bytes: number, t: Messages, decimals = 0): string {
  const { units } = qbittorrentTextsFor(t);
  let [value, unit] = [Math.max(0, bytes || 0) / 1000, 0];
  const digits = () => (unit === 0 || value >= 99.95 ? 0 : 1);
  // 999.96 would be written 1 000.
  while (unit < units.length - 1 && (unit === 0 ? Math.ceil(value) : Number(value.toFixed(digits()))) >= 1000) [value, unit] = [value / 1000, unit + 1];
  if (unit === 0) value = Math.ceil(value);
  const number = new Intl.NumberFormat(t.locale, { minimumFractionDigits: Math.min(decimals, digits()), maximumFractionDigits: digits() });
  return `${number.format(value)}\u00a0${units[unit]}`;
}

/** Always with its decimal: it changes every second, and would jump. */
export const speedText = (bytes: number, t: Messages): string => qbittorrentTextsFor(t).perSecond(sizeText(bytes, t, 1));

/** Empty when nobody knows, or when it is too far to mean anything. */
export function durationText(seconds: number | null, t: Messages): string {
  if (seconds === null || !(seconds >= 0) || seconds > 60 * 86_400) return "";
  const text = qbittorrentTextsFor(t);
  if (seconds < 60) return text.soon;
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return text.minutes(minutes);
  if (minutes < 1440) return text.hours(Math.floor(minutes / 60), String(minutes % 60).padStart(2, "0"));
  const hours = Math.round(minutes / 60);
  return text.days(Math.floor(hours / 24), hours % 24);
}

/** Never 100 before the end. */
export const percentText = (progress: number, t: Messages): string =>
  qbittorrentTextsFor(t).percent(Math.max(0, Math.min(progress < 1 ? 99 : 100, Math.floor(progress * 100))));

const known = (time: string | null): Date | undefined => {
  const date = time ? new Date(time) : undefined;
  return date && !Number.isNaN(date.getTime()) ? date : undefined;
};

/** For the time alone, when it is of today. */
export function momentText(time: string | null, now: Date, t: Messages): string {
  const date = known(time);
  if (!date) return "";
  const { endedAt, endedOn } = qbittorrentTextsFor(t);
  if (date.toDateString() === now.toDateString()) return endedAt(clockText(time, t));
  const sameYear = date.getFullYear() === now.getFullYear();
  return endedOn(date.toLocaleDateString(t.locale, { day: "numeric", month: "long", ...(sameYear ? {} : { year: "numeric" }) }));
}

export const clockText = (time: string | null, t: Messages): string => known(time)?.toLocaleTimeString(t.locale, { hour: "2-digit", minute: "2-digit" }) ?? "";
