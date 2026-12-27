import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { countdownFrom, defaults, Session, skipStep } from "./session.svelte";
import type { Settings, Track, View } from "./types";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

const keys: Record<string, string> = { l: "ArrowLeft", r: "ArrowRight", u: "ArrowUp", d: "ArrowDown", o: "Enter", b: "Escape" };
const audios: Track[] = [{ id: 1, language: "fre" }, { id: 2, language: "eng" }];
const subtitles: Track[] = [{ id: 1, language: "fre" }, { id: 4, language: "eng" }];
const playing: View = {
  serial: 1, video: 1, title: "a", position: 1000, duration: 6000, paused: false, loading: false, speed: 1,
  audio: 2, subtitle: 0, audios, subtitles, previous: false, next: true, nextTitle: "b", error: "", ended: false, resumed: 0,
  chapters: [0, 900, 2000].map((time) => ({ title: "", time })),
  picture: { width: 1920, height: 1080, hdr: false, codec: "h264", hardware: true },
};

function start(news: Partial<View> = {}, settings: Partial<Settings> = {}) {
  const calls = { send: vi.fn(), save: vi.fn(), refresh: vi.fn(), leave: vi.fn(), close: vi.fn() };
  const session = new Session({ settings: { ...defaults, ...settings }, ...calls });
  let view = { ...playing, ...news };
  const report = (more: Partial<View>) => session.report((view = { ...view, ...more, serial: view.serial + 1 }));
  session.report(view);
  const press = (letters: string, repeat = false) => [...letters].forEach((letter) => session.press(keys[letter]!, repeat));
  /** 30 times a second, as a keyboard does. */
  const hold = (letter: string, time: number) => {
    press(letter);
    for (let gone = 0; gone < time; gone += 33) {
      vi.advanceTimersByTime(33);
      press(letter, true);
    }
  };
  /** Down leads to the buttons, on "play"; then to the one asked for. */
  const reach = (action: Session["button"]) => {
    press("d");
    while (session.button !== action) press("r");
  };
  const now = () => (session.tick(), session.position);
  return { session, ...calls, report, press, hold, reach, now };
}

describe("a video that starts", () => {
  test("is greeted once it plays, for a while", () => {
    const { session, report } = start({ loading: true });
    expect(session.welcome).toBe(false);
    report({ loading: false });
    expect(session.welcome).toBe(true);
    vi.advanceTimersByTime(7000);
    expect(session.welcome).toBe(false);
    expect(session.panel).toBe("");
  });

  test("is not greeted under the bar, which would come back after it", () => {
    const { session, press, report } = start({ loading: true });
    press("d");
    report({ loading: false });
    expect(session.welcome).toBe(false);
  });

  test("goes back to its start with Up, when it was resumed", () => {
    const { session, press, send } = start({ resumed: 1000 });
    press("u");
    expect(send.mock.calls).toEqual([[{ do: "seek", value: 0 }]]);
    expect(session.panel).toBe("bar");
  });

  test("opens the buttons with Up otherwise", () => {
    const { session, press, send } = start();
    press("u");
    expect(send).not.toHaveBeenCalled();
    expect([session.panel, session.row, session.button]).toEqual(["bar", "buttons", "play"]);
  });

  test("only leaves while nothing is known of it", () => {
    const calls = { send: vi.fn(), save: vi.fn(), refresh: vi.fn(), leave: vi.fn(), close: vi.fn() };
    const session = new Session({ settings: defaults, ...calls });
    for (const key of ["Enter", "Enter", "ArrowDown", "ArrowRight"]) expect(session.press(key, false)).toBe(true);
    expect(session.panel).toBe("");
    expect(calls.send).not.toHaveBeenCalled();
    session.press("Escape", false);
    expect(calls.leave).toHaveBeenCalledOnce();
  });

  test("a short wait is not told, a long one is said to be slow", () => {
    const { session, report } = start({ loading: true });
    vi.advanceTimersByTime(499);
    expect(session.waiting).toBe("");
    vi.advanceTimersByTime(1);
    expect(session.waiting).toBe("loading");
    vi.advanceTimersByTime(7500);
    expect(session.waiting).toBe("slow");
    report({ loading: false });
    expect(session.waiting).toBe("");
  });
});

describe("keys while it plays", () => {
  test("OK pauses, and shows the bar", () => {
    const { session, press, send } = start();
    press("o");
    expect(send).toHaveBeenLastCalledWith({ do: "pause" });
    expect(session.view!.paused).toBe(true);
    expect([session.panel, session.row]).toEqual(["bar", "line"]);
    press("o");
    expect(send).toHaveBeenLastCalledWith({ do: "play" });
  });

  test("Back leaves, and closes the bar first", () => {
    const { session, press, leave } = start();
    press("db");
    expect(session.panel).toBe("");
    expect(leave).not.toHaveBeenCalled();
    press("b");
    expect(leave).toHaveBeenCalledOnce();
  });

  test("the bar goes away by itself, unless the video is paused", () => {
    const { session, press } = start();
    press("d");
    vi.advanceTimersByTime(4000);
    expect(session.panel).toBe("");
    press("o");
    vi.advanceTimersByTime(30_000);
    expect(session.panel).toBe("bar");
  });

  test("a pause from the phone shows the bar", () => {
    const { session, report } = start();
    report({ paused: true });
    expect(session.panel).toBe("bar");
  });

  test("the buttons are those that do something", () => {
    expect(start().session.bar).toEqual(["play", "next", "audio", "subtitles", "options", "restart"]);
    expect(start({ audios: [], subtitles: [], next: false, duration: 0 }).session.bar).toEqual(["play", "options"]);
  });

  test("other keys are left alone, and a held OK acts once", () => {
    const { session, send } = start();
    expect(session.press("a", false)).toBe(false);
    session.press("Enter", true);
    expect(send).not.toHaveBeenCalled();
  });
});

describe("the time", () => {
  test("goes on by itself, at the speed of the video", () => {
    const { report, now } = start();
    vi.advanceTimersByTime(3000);
    expect(now()).toBeCloseTo(1003);
    report({ position: 1003, speed: 2 });
    vi.advanceTimersByTime(3000);
    expect(now()).toBeCloseTo(1009);
    report({ position: 1009, loading: true });
    vi.advanceTimersByTime(3000);
    expect(now()).toBeCloseTo(1009);
  });

  test("what is left counts the speed", () => {
    expect(start({ speed: 2 }).session.left).toBe(2500);
  });

  test("steps get longer", () => {
    expect([0, 4, 5, 9, 10, 19, 20].map((count) => skipStep(count, 7200))).toEqual([10, 10, 30, 30, 60, 60, 120]);
    expect(skipStep(20, 1200)).toBe(60);
  });

  test("the video moves once, when the key rests", () => {
    const { session, press, send } = start({ paused: true });
    press("rrr");
    expect(session.seeking).toBe(true);
    expect(session.position).toBe(1030);
    vi.advanceTimersByTime(299);
    expect(send).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(send.mock.calls).toEqual([[{ do: "seek", value: 1030 }]]);
    expect(session.seeking).toBe(false);
  });

  test("the other way starts slowly again", () => {
    const { session, press } = start({ paused: true });
    press("rrrrrrl");
    expect(session.position).toBe(1000 + 50 + 30 - 10);
  });

  test("a held key moves ten times a second at most", () => {
    const { session, hold } = start({ paused: true, duration: 7200, position: 0 });
    hold("r", 990);
    // 50 s for the first five, 150 s for the next five.
    expect(session.position).toBeLessThanOrEqual(200);
    expect(session.position).toBeGreaterThanOrEqual(110);
  });

  test("does not go past the ends", () => {
    const { session, press } = start({ paused: true, position: 5990 });
    press("rr");
    expect(session.position).toBe(5998);
    session.pointLine(0);
    press("l");
    expect(session.position).toBe(0);
  });

  test("without a duration, there is no line to go on", () => {
    const { session, press, send } = start({ duration: 0 });
    press("r");
    vi.advanceTimersByTime(1000);
    expect(send).not.toHaveBeenCalled();
    expect(session.row).toBe("buttons");
  });

  test("news from before a move do not bring it back", () => {
    const { session, report, now } = start({ paused: true });
    session.pointLine(0.5);
    vi.advanceTimersByTime(100);
    report({ position: 1000 });
    expect(now()).toBe(3000);
    report({ position: 3001 });
    expect(now()).toBe(3001);
    vi.advanceTimersByTime(5000);
    expect(now()).toBe(3001);
  });

  test("but they were right if nothing newer comes", () => {
    const { session, report, now } = start({ paused: true });
    session.pointLine(0.5);
    vi.advanceTimersByTime(100);
    report({ position: 4000 });
    expect(now()).toBe(3000);
    vi.advanceTimersByTime(2000);
    expect(now()).toBe(4000);
  });

  test("a click on the line goes there", () => {
    const { session, send } = start();
    session.pointLine(0.25);
    expect(send).toHaveBeenCalledWith({ do: "seek", value: 1500 });
  });
});

describe("a controller", () => {
  test("LT and RT go far, and their steps add up", () => {
    const { session, send } = start({ paused: true });
    session.padButton("PageDown", false);
    session.padButton("PageDown", true);
    vi.advanceTimersByTime(300);
    expect(send.mock.calls).toEqual([[{ do: "seek", value: 1240 }]]);
    expect(session.panel).toBe("bar");
  });

  test("LB and RB go from one chapter to the next", () => {
    const { session, send } = start({ paused: true });
    session.padButton("PreviousTab", false);
    session.padButton("PreviousTab", false);
    session.padButton("NextTab", false);
    session.padButton("NextTab", false);
    session.padButton("NextTab", false);
    expect(send.mock.calls.map(([{ value }]) => value)).toEqual([900, 0, 900, 2000]);
  });

  test("in a panel, they go to the next one, and the triggers over four lines", () => {
    const { session, reach, press } = start();
    reach("subtitles");
    press("o");
    session.padButton("PageDown", false);
    expect(session.focus).toBe(4);
    session.padButton("NextTab", false);
    expect(session.sheet).toBe("options");
    session.padButton("NextTab", false);
    expect(session.sheet).toBe("audio");
    press("b");
    expect([session.panel, session.row]).toEqual(["bar", "buttons"]);
  });

  test("X pauses, Menu shows the bar, the others are those of the remote", () => {
    const { session, send, leave } = start();
    session.padButton("Erase", false);
    expect(send).toHaveBeenLastCalledWith({ do: "pause" });
    session.padButton("Menu", false);
    expect(session.panel).toBe("");
    session.padButton("Menu", false);
    expect([session.panel, session.row]).toEqual(["bar", "buttons"]);
    session.padButton("Escape", false);
    session.padButton("Escape", false);
    expect(leave).toHaveBeenCalledOnce();
  });

  test("nothing far away from an end or an error", () => {
    const { session, report, send } = start({ next: false });
    report({ ended: true });
    for (const key of ["PageDown", "NextTab", "Erase", "Menu"]) expect(session.padButton(key, false)).toBe(true);
    expect(send).not.toHaveBeenCalled();
    expect(session.panel).toBe("");
  });
});

describe("panels", () => {
  test("open on what is chosen, and ask for the settings", () => {
    const { session, reach, press, refresh } = start();
    reach("audio");
    press("o");
    expect(session.sheet).toBe("audio");
    expect(session.focus).toBe(1);
    expect(refresh).toHaveBeenCalledOnce();
  });

  test("choosing a track shows it at once", () => {
    const { session, reach, press, send } = start();
    reach("subtitles");
    press("oddo");
    expect(send).toHaveBeenLastCalledWith({ do: "subtitle", value: 4 });
    expect(session.view!.subtitle).toBe(4);
    press("uuo");
    expect(send).toHaveBeenLastCalledWith({ do: "subtitle", value: 0 });
  });

  test("the focus goes round, but a held key stops at the end", () => {
    const { session, reach, press } = start();
    reach("subtitles");
    press("ou");
    expect(session.focus).toBe(4);
    press("d", true);
    expect(session.focus).toBe(4);
    press("d");
    expect(session.focus).toBe(0);
  });

  test("a delay adds up without noise, and OK takes it back", () => {
    const { reach, press, save } = start();
    reach("subtitles");
    press("ourrr");
    expect(save).toHaveBeenLastCalledWith({ ...defaults, subtitleDelay: 0.3 });
    press("o");
    expect(save).toHaveBeenLastCalledWith(defaults);
    save.mockClear();
    press("o");
    expect(save).not.toHaveBeenCalled();
  });

  test("the size stops at its limits", () => {
    const { session, reach, press } = start({}, { subtitleSize: 190 });
    reach("subtitles");
    press("ouu");
    expect(session.focused).toMatchObject({ name: "subtitleSize", more: true });
    press("rr");
    expect(session.settings.subtitleSize).toBe(200);
    expect(session.focused).toMatchObject({ more: false });
  });

  test("speed, picture and switches", () => {
    const { session, reach, press, send, save } = start();
    reach("options");
    press("odrr");
    expect(send).toHaveBeenLastCalledWith({ do: "speed", value: 1.5 });
    press("o");
    expect(send).toHaveBeenLastCalledWith({ do: "speed", value: 1 });
    press("do");
    expect(session.settings.fit).toBe("fill");
    press("ddo");
    expect(save).toHaveBeenLastCalledWith({ ...defaults, fit: "fill", passthrough: true });
  });

  test("a chapter is gone to, and Back goes back one level at a time", () => {
    const { session, reach, press, send } = start();
    reach("options");
    press("oo");
    expect(session.sheet).toBe("chapters");
    expect(session.focus).toBe(1);
    press("b");
    expect(session.sheet).toBe("options");
    press("b");
    expect([session.panel, session.button]).toEqual(["bar", "options"]);
    press("oodo");
    expect(send).toHaveBeenLastCalledWith({ do: "seek", value: 2000 });
    expect(session.panel).toBe("bar");
  });

  test("leave a video that plays after a minute", () => {
    const { session, reach, press } = start();
    reach("audio");
    press("o");
    vi.advanceTimersByTime(59_000);
    expect(session.sheet).toBe("audio");
    vi.advanceTimersByTime(1000);
    expect(session.panel).toBe("");
  });

  test("the delays of a video are not for the next one", () => {
    const { session, report } = start({}, { audioDelay: 1, subtitleDelay: 2, subtitleSize: 120 });
    expect(session.settings.audioDelay).toBe(1);
    report({ video: 2, title: "b" });
    expect(session.settings).toEqual({ ...defaults, subtitleSize: 120 });
  });

  test("the mouse puts the focus where it is", () => {
    const { session, press } = start();
    press("d");
    session.point("buttons", 2);
    press("o");
    expect(session.sheet).toBe("audio");
    session.point("rows", 0);
    press("o");
    expect(session.view!.audio).toBe(1);
  });
});

describe("the end", () => {
  test("the next video comes after a countdown, asked for once", () => {
    const { session, report, press, send } = start();
    report({ ended: true, position: 6000 });
    expect(session.countdown).toBe(countdownFrom);
    vi.advanceTimersByTime(countdownFrom * 1000 - 1);
    expect(session.countdown).toBe(1);
    expect(send).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(session.going).toBe(true);
    press("oro");
    expect(send.mock.calls).toEqual([[{ do: "next" }]]);
    report({ video: 2, title: "b", ended: false, position: 0 });
    expect([session.going, session.countdown, session.welcome]).toEqual([false, 0, true]);
  });

  test("OK does not wait, and Back stops the countdown", () => {
    const first = start();
    first.report({ ended: true });
    first.press("oo");
    expect(first.send.mock.calls).toEqual([[{ do: "next" }]]);

    const { session, report, press, send, close } = start();
    report({ ended: true });
    press("b");
    expect(session.countdown).toBe(0);
    vi.advanceTimersByTime(20_000);
    expect(send).not.toHaveBeenCalled();
    press("b");
    expect(close).toHaveBeenCalledOnce();
  });

  test("the same news again does not start it again", () => {
    const { session, report } = start();
    report({ ended: true });
    vi.advanceTimersByTime(3000);
    report({});
    expect(session.countdown).toBe(countdownFrom - 3);
  });

  test.each([[{ next: false }, {}, ["again", "back"]], [{}, { autoNext: false }, ["next", "again", "back"]]] as const)("nothing comes by itself: %j %j", (news, settings, actions) => {
    const { session, report } = start(news, settings);
    report({ ended: true });
    expect(session.countdown).toBe(0);
    expect(session.endActions).toEqual(actions);
  });

  test("it can be watched again, or closed", () => {
    const { report, press, send, close } = start({ next: false });
    report({ ended: true });
    press("o");
    expect(send.mock.calls).toEqual([[{ do: "seek", value: 0 }], [{ do: "play" }]]);
    press("ro");
    expect(close).toHaveBeenCalledOnce();
  });
});

describe("errors", () => {
  test.each([
    ["missing", true, { do: "play" }],
    ["engine", true, { do: "play" }],
    ["unreadable", true, { do: "next" }],
    ["unreadable", false, undefined],
  ] as const)("%s, with a next one %s", (error, next, order) => {
    const { session, report, press, send, close } = start({ next });
    press("dr");
    report({ error });
    expect(session.panel).toBe("");
    press("o");
    expect(send.mock.calls).toEqual(order ? [[order]] : []);
    press("b");
    expect(close).toHaveBeenCalledOnce();
  });
});

describe("nobody there", () => {
  test("what stands still loses light, until a press", () => {
    const { session, press } = start();
    press("o");
    vi.advanceTimersByTime(60_000);
    expect(session.dim).toBe(true);
    press("d");
    expect(session.dim).toBe(false);
  });

  test("a video that plays does not", () => {
    const { session, report } = start({ paused: true });
    vi.advanceTimersByTime(60_000);
    expect(session.dim).toBe(true);
    report({ paused: false });
    vi.advanceTimersByTime(120_000);
    expect(session.dim).toBe(false);
    expect(session.panel).toBe("");
  });

  test("a small picture has no menus", () => {
    const { session, press } = start();
    press("d");
    session.shrink();
    expect([session.panel, session.welcome]).toEqual(["", false]);
  });
});
