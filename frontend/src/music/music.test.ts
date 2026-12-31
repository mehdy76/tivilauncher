import { describe, expect, it, test, vi } from "vitest";
import type { Backend } from "../backend";
import { languages } from "../i18n";
import en from "../i18n/en";
import type { Music, Snapshot } from "../types";
import { buildMusic, musicLine, positionOf } from "./music";
import { MusicPage } from "./musicPage.svelte";

const music = (change: Partial<Music> = {}): Music => ({
  title: "Song", artist: "Singer", album: "Record", cover: "", playing: true, position: 60_000, at: 1000, length: 240_000, remote: true, ...change,
});

describe("the music of a device", () => {
  it("counts the time between what the launcher tells", () => {
    expect(positionOf(music(), 11_000)).toBe(70_000);
    expect(positionOf(music({ playing: false }), 11_000)).toBe(60_000);
    expect(positionOf(music(), 999_000)).toBe(240_000);
    expect(positionOf(music(), 0)).toBe(60_000); // the page looks at its clock each second
  });

  test.each(Object.entries(languages))("%s says what plays", (_, t) => {
    const words = t.cast.music;
    const view = buildMusic(music(), 1000, false, t);
    expect(view).toMatchObject({ title: "Song", by: "Singer", state: words.playing, note: "", time: { share: 0.25, at: "1:00", length: "4:00" } });
    expect(view.buttons.map(({ label }) => label)).toEqual([words.previous, words.pause, words.next]);
    expect(buildMusic(music({ playing: false }), 0, true, t)).toMatchObject({ state: words.paused, note: words.deaf });
    expect(buildMusic(music({ title: "", length: 0, remote: false }), 0, false, t)).toMatchObject({ title: words.untitled, time: undefined, buttons: [], note: words.noRemote });
  });

  it("has one line for the other screens", () => {
    expect(musicLine(music())).toBe("Song · Singer");
    expect(musicLine(music({ title: "", artist: "" }))).toBe("AirPlay");
    expect(musicLine(music({ playing: false }))).toBe("");
    expect(musicLine(null)).toBe("");
  });

  it("asks the device, and tells when it does not obey", async () => {
    const controlMusic = vi.fn<Backend["controlMusic"]>().mockResolvedValue(true);
    const closeScreen = vi.fn();
    const snapshot = { cast: { music: music() } } as Snapshot;
    const page = new MusicPage({ backend: { controlMusic, closeScreen } as unknown as Backend, snapshot: () => snapshot, t: () => en });
    const press = async (key: string, direction?: "left" | "right") => {
      page.press({ key, repeat: false }, direction);
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    };
    await press("Enter");
    await press("ArrowRight", "right");
    await press("ArrowRight", "right");
    await press("Enter");
    expect(controlMusic.mock.calls).toEqual([["play"], ["next"]]);
    expect(page.view(0)?.note).toBe("");
    controlMusic.mockResolvedValue(false);
    await press("Enter");
    expect(page.view(0)?.note).toBe(en.cast.music.deaf);
    snapshot.cast.music = music({ remote: false });
    await press("Enter");
    expect(controlMusic).toHaveBeenCalledTimes(3);
    await press("Escape");
    expect(closeScreen).toHaveBeenCalledOnce();
  });
});
