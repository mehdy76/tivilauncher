import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Snapshot } from "../types";
import type { Feed } from "./feed";
import { delays, patience, Player, slowPatience, type Status } from "./player";
import { buildRadio, radioLine } from "./radio";
import en from "./radio.en";

class Stream {
  currentTime = 0;
  ended = false;
  error = null;
  src = "";
  onplaying: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onended: (() => void) | null = null;
  onpause: (() => void) | null = null;
  play = vi.fn(() => Promise.resolve());
  pause = vi.fn();
  load = vi.fn();
  removeAttribute = vi.fn(() => (this.src = ""));
}

describe("the player", () => {
  let streams: Stream[];
  let status: Status[];
  let paused: () => void;
  let player: Player;
  const fip = { id: "fip", url: "https://example.com/fip" };
  const last = () => streams.at(-1)!;
  let slow: boolean;
  const from: Feed = (_, url, { start }) => (start(url, slow), () => {});

  beforeEach(() => {
    vi.useFakeTimers();
    streams = [];
    status = [];
    paused = vi.fn();
    slow = false;
    player = new Player(
      (s) => status.push(s),
      () => paused(),
      () => {
        streams.push(new Stream());
        return last() as unknown as HTMLAudioElement;
      },
      from,
    );
  });
  afterEach(() => vi.useRealTimers());

  it("connects once, and stops", () => {
    player.follow(fip, false, true);
    player.follow({ ...fip }, false, true);
    expect(streams).toHaveLength(1);
    expect(last().src).toBe(fip.url);
    last().onplaying!();
    const stream = last();
    player.stop();
    expect(stream.pause).toHaveBeenCalled();
    expect(stream.onpause).toBeNull();
    expect(status).toEqual(["loading", "playing", ""]);
  });

  it("waits longer before each attempt", () => {
    player.follow(fip, false, true);
    for (const delay of [...delays, delays.at(-1)!]) {
      const count = streams.length;
      last().onerror!();
      vi.advanceTimersByTime(delay * 1000 - 1);
      expect(streams).toHaveLength(count);
      vi.advanceTimersByTime(1);
      expect(streams).toHaveLength(count + 1);
    }
    expect(status.at(-1)).toBe("retrying");
  });

  it("gives up on a stream that stays still", () => {
    player.follow(fip, false, true);
    vi.advanceTimersByTime((patience + 1) * 1000);
    expect(status.at(-1)).toBe("retrying");
    vi.advanceTimersByTime(delays[0]! * 1000);
    expect(streams).toHaveLength(2);
  });

  it("gives longer to a stream that the element reads by itself", () => {
    slow = true;
    player.follow(fip, false, true);
    vi.advanceTimersByTime((slowPatience - 1) * 1000);
    expect(status.at(-1)).toBe("loading");
    vi.advanceTimersByTime(1000);
    expect(status.at(-1)).toBe("retrying");
  });

  it("pauses while the user speaks, and waits for the network", () => {
    player.follow(fip, false, true);
    player.follow(fip, true, true);
    expect(status.at(-1)).toBe("held");
    player.follow(fip, false, false);
    expect(status.at(-1)).toBe("offline");
    vi.advanceTimersByTime(120_000);
    expect(streams).toHaveLength(1);
    player.follow(fip, false, true);
    expect(streams).toHaveLength(2);
  });

  it("tells when something else pauses it", () => {
    player.follow(fip, false, true);
    last().onpause!();
    expect(paused).toHaveBeenCalledOnce();
  });
});

describe("the screen", () => {
  const station = (id: string) => ({ id, name: id.toUpperCase(), url: "", hue: 0, favourite: false });
  const snapshot = { radio: { stations: [station("a"), station("b")], playing: "b", last: "b" } } as Snapshot;

  it("says what plays", () => {
    expect(radioLine(snapshot, "playing", en)).toBe("Playing: B");
    expect(radioLine(snapshot, "retrying", en)).toContain("does not answer");
    expect(radioLine(snapshot, "", en)).toBe("");
    const view = buildRadio(snapshot, "playing", "b", en);
    expect(view.focused).toBe(1);
    expect(view.stations.map((s) => s.state)).toEqual(["", "Playing"]);
  });
});
