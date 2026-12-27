import type { Settings, Track, View } from "./types";
import type { AdjustName } from "./session.svelte";
import type { Words } from "./words";

// What the files say, as people know it.

/** Undetermined, several, none, or not coded: no name to give. */
const unnamed = ["", "und", "mul", "mis", "zxx"];

/** "fre" and "ger" of the files are "fr" and "de": Intl.Locale knows both. */
export function languageName(code: string, locale: string): string {
  if (unnamed.includes(code.toLowerCase())) return "";
  try {
    const name = new Intl.DisplayNames(locale, { type: "language", fallback: "none" }).of(new Intl.Locale(code.replaceAll("_", "-")).toString()) ?? "";
    return name.slice(0, 1).toLocaleUpperCase(locale) + name.slice(1);
  } catch {
    return ""; // not a code
  }
}

/** By the name that mpv gives. */
const codecs: Record<string, string> = {
  eac3: "Dolby Digital+", ac3: "Dolby Digital", truehd: "Dolby TrueHD", ac4: "Dolby AC-4", dts: "DTS", vorbis: "Vorbis", opus: "Opus", wmav2: "WMA", wmapro: "WMA Pro",
  subrip: "SRT", hdmv_pgs_subtitle: "PGS", dvd_subtitle: "VobSub", dvb_subtitle: "DVB", webvtt: "WebVTT", eia_608: "CC",
  h264: "H.264", h263: "H.263", mpeg4: "MPEG-4", mpeg2video: "MPEG-2", mpeg1video: "MPEG-1", vc1: "VC-1", prores: "ProRes", theora: "Theora",
};

/** "" for the plain text of an MP4, which has no name. */
export const codecName = (codec: string): string => (codec === "mov_text" ? "" : codecs[codec] ?? (codec.startsWith("pcm") ? "PCM" : codec.toUpperCase().replaceAll("_", " ")));

export interface TrackText {
  name: string;
  /** What tells it from another in the same language. */
  note: string;
}

function trackText(track: Track, w: Words, locale: string): TrackText {
  const language = languageName(track.language ?? "", locale);
  // That of a file next to the video is its name, which says nothing.
  const title = track.external ? "" : (track.title?.trim() ?? "");
  const same = title.toLocaleLowerCase(locale) === language.toLocaleLowerCase(locale);
  const note = [
    language && !same && title,
    track.forced && w.forced,
    track.external && w.external,
    track.channels && (w.channels[track.channels] ?? w.otherChannels(track.channels)),
    track.codec && codecName(track.codec),
  ];
  return { name: language || title || w.track(track.id), note: note.filter(Boolean).join(" · ") };
}

/** Two that read the same are numbered. */
export function trackTexts(tracks: Track[], w: Words, locale: string): Map<number, TrackText> {
  const seen = new Map<string, number>();
  return new Map(tracks.map((track) => {
    const text = trackText(track, w, locale);
    const key = `${text.name}\n${text.note}`;
    const count = (seen.get(key) ?? 0) + 1;
    seen.set(key, count);
    return [track.id, count > 1 ? { ...text, name: `${text.name} (${count})` } : text];
  }));
}

/** "4K · HDR · HEVC", and what may explain a picture that jerks. */
export function pictureText({ width, height, hdr, codec, hardware }: View["picture"], w: Words): string {
  if (!height) return "";
  // Films are wide, and old ones narrow: one of the two sides tells.
  const size = [[3800, 2100, "4K"], [2500, 1400, "1440p"], [1900, 1060, "1080p"], [1260, 700, "720p"]] as const;
  const known = size.find(([wide, high]) => width >= wide || height >= high)?.[2] ?? `${width} × ${height}`;
  return [known, hdr && "HDR", codec && codecName(codec), !hardware && w.processor].filter(Boolean).join(" · ");
}

/** With hours for all the times of a video that has some. */
export function clock(seconds: number, duration: number): string {
  const s = Math.floor(seconds);
  const two = (n: number) => String(n).padStart(2, "0");
  if (Math.max(seconds, duration) < 3600) return `${Math.floor(s / 60)}:${two(s % 60)}`;
  return `${Math.floor(s / 3600)}:${two(Math.floor(s / 60) % 60)}:${two(s % 60)}`;
}

export const speedText = (speed: number, locale: string): string => `${new Intl.NumberFormat(locale).format(speed)}×`;

/** The value of a line that the arrows change. */
export function adjustText(name: AdjustName, settings: Settings, speed: number, w: Words, locale: string): string {
  if (name === "speed") return speedText(speed, locale);
  if (name === "fit") return w.fit[settings.fit];
  if (name === "subtitleSize") return w.percent(String(settings.subtitleSize));
  return w.seconds(new Intl.NumberFormat(locale, { minimumFractionDigits: settings[name] === 0 ? 0 : 1, maximumFractionDigits: 1, signDisplay: "exceptZero" }).format(settings[name]));
}
