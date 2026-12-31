import type { Messages } from "../i18n";
import type { Music, MusicButton } from "../types";
import { barIcons, pauseIcon } from "../video/icons";
import { clock } from "../video/names";

export const musicButtons: MusicButton[] = ["previous", "play", "next"];

export interface MusicView {
  title: string;
  by: string;
  album: string;
  cover: string;
  state: string;
  /** Undefined when the length is unknown, as for a radio. */
  time: { share: number; at: string; length: string } | undefined;
  buttons: { id: string; icon: string; label: string }[];
  /** What prevents the buttons. */
  note: string;
}

/** Where the title is, in milliseconds: the launcher only tells when that is not what it was. */
export const positionOf = ({ position, at, playing, length }: Music, now: number): number =>
  Math.max(0, Math.min(length || Infinity, position + (playing ? Math.max(0, now - at) : 0)));

export function buildMusic(music: Music, now: number, deaf: boolean, { cast: { music: words } }: Messages): MusicView {
  const { title, artist, album, cover, playing, length, remote } = music;
  const position = positionOf(music, now);
  const label = { previous: words.previous, play: playing ? words.pause : words.play, next: words.next };
  return {
    title: title || words.untitled,
    by: artist,
    album: album === title ? "" : album,
    cover,
    state: playing ? words.playing : words.paused,
    time: length > 0 ? { share: position / length, at: clock(position / 1000, length / 1000), length: clock(length / 1000, length / 1000) } : undefined,
    buttons: remote ? musicButtons.map((id) => ({ id, icon: id === "play" && playing ? pauseIcon : barIcons[id], label: label[id] })) : [],
    note: !remote ? words.noRemote : deaf ? words.deaf : "",
  };
}

/** One line about it, for the other screens. */
export const musicLine = (music: Music | null | undefined): string =>
  music?.playing ? [music.title, music.artist].filter(Boolean).join(" · ") || "AirPlay" : "";
