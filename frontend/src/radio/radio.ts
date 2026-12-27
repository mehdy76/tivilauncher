import type { ScreenView, Snapshot, Station } from "../types";
import type { Status } from "./player";
import type { RadioTexts } from "./radio.fr";

export const columns = 4;

export interface RadioView extends ScreenView {
  stations: (Station & { state: string; playing: boolean })[];
  focused: number;
  /** What plays, or what to do. */
  status: string;
  /** The sound can be heard. */
  sounding: boolean;
  hint: string;
  favourite: string;
}

export const playingStation = ({ radio }: Snapshot): Station | undefined => radio.stations.find(({ id }) => id === radio.playing);

/** One line about what plays, "" when nothing does. */
export function radioLine(snapshot: Snapshot, status: Status, text: RadioTexts): string {
  const name = playingStation(snapshot)?.name;
  if (!name || !status) return "";
  const words = { playing: text.listening, loading: text.loading, retrying: text.retrying, offline: text.offline, held: text.held };
  return words[status](name);
}

export function buildRadio(snapshot: Snapshot, status: Status, focus: string, text: RadioTexts): RadioView {
  const { stations, playing } = snapshot.radio;
  const state = { "": "", playing: text.playing, loading: text.connecting, retrying: text.failing, offline: text.waiting, held: text.paused }[status];
  const focused = Math.max(0, stations.findIndex(({ id }) => id === focus));
  return {
    title: text.title,
    hue: 50,
    note: "",
    stations: stations.map((s) => ({ ...s, playing: s.id === playing, state: s.id === playing ? state : "" })),
    focused,
    status: radioLine(snapshot, status, text) || text.choose,
    sounding: status === "playing",
    hint: text.hint,
    favourite: text.favourite,
  };
}
