import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { overlap } from "./geometry";
import { maxStreams, Session, type Kind, type Live, type Status } from "./session.svelte";
import { defaults, type PlayerSettings } from "./settings";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

const live = (login: string): Live => ({ login, name: login.toUpperCase(), title: "", game: "", viewers: 1, thumbnail: "" });
const keys: Record<string, string> = { l: "ArrowLeft", r: "ArrowRight", u: "ArrowUp", d: "ArrowDown", o: "Enter", b: "Escape" };

function start(settings: Partial<PlayerSettings> = {}, chat = false) {
  const calls = { tell: vi.fn(), save: vi.fn(), refresh: vi.fn(), add: vi.fn(), leave: vi.fn(), close: vi.fn() };
  const session = new Session({ settings: { ...defaults, ...settings }, chat, ...calls });
  session.lives = ["a", "b", "c", "d", "e"].map(live);
  const play = (value: string, beside = false, kind: Kind = "channel") => session.obey({ kind, value, beside });
  const of = (value: string) => session.streams.find((stream) => stream.value === value)!;
  const report = (value: string, status: Status) => session.report(of(value).id, { status });
  const press = (letters: string, repeat = false) => [...letters].forEach((letter) => session.press(keys[letter]!, repeat));
  const names = () => session.streams.map(({ value }) => value);
  /** Each one playing, next to the ones before. */
  const watch = (...values: string[]) => values.forEach((value) => (play(value, true), report(value, "playing")));
  return { session, ...calls, play, of, report, press, names, watch };
}

describe("orders", () => {
  test("the first one plays, and is greeted once its advertisement is over", () => {
    const { session, play, report, names } = start();
    play("a");
    expect(names()).toEqual(["a"]);
    expect(session.current).toMatchObject({ value: "a", status: "opening" });
    report("a", "ad");
    expect(session.welcome).toBe(false);
    report("a", "playing");
    expect(session.welcome).toBe(true);
    vi.advanceTimersByTime(6000);
    expect(session.welcome).toBe(false);
  });

  test("zapping keeps the old stream until the new one is past its advertisement", () => {
    const { session, watch, play, report, names } = start();
    watch("a", "b");
    play("c");
    report("c", "ad");
    expect(names()).toEqual(["a", "b", "c"]);
    expect(session.current!.value).toBe("a");
    expect(session.notice).toEqual({ what: "coming", name: "C" });
    report("c", "playing");
    expect(names()).toEqual(["c", "b"]);
    expect(session.current!.value).toBe("c");
    expect(session.notice).toBeUndefined();
  });

  test("zapping twice drops the one that was coming", () => {
    const { watch, play, names } = start();
    watch("a");
    play("b");
    play("c");
    expect(names()).toEqual(["a", "c"]);
  });

  test.each<Status>(["ad", "paused", "blocked"])("what is %s is replaced at once", (status) => {
    const { session, watch, play, report, names } = start();
    watch("a");
    report("a", status);
    play("b");
    expect(names()).toEqual(["b"]);
    expect(session.current!.value).toBe("b");
  });

  test.each([["ended", "offline"], ["blocked", "blocked"]] as const)("a channel that is %s leaves the old one", (status, what) => {
    const { session, watch, play, report, names, close } = start();
    watch("a");
    play("b");
    report("b", status);
    expect(names()).toEqual(["a"]);
    expect(session.notice).toEqual({ what, name: "B" });
    vi.advanceTimersByTime(6000);
    expect(session.notice).toBeUndefined();
    expect(close).not.toHaveBeenCalled();
  });

  test("beside adds, up to four", () => {
    const { session, watch, play, names } = start();
    watch("a", "b", "c", "d");
    expect(names()).toHaveLength(maxStreams);
    play("e", true);
    expect(names()).toEqual(["a", "b", "c", "d"]);
    expect(session.notice?.what).toBe("full");
  });

  test("with four, changing one does not wait", () => {
    const { session, watch, play, names } = start();
    watch("a", "b", "c", "d");
    play("e");
    expect(names()).toEqual(["e", "b", "c", "d"]);
    expect(session.current!.value).toBe("e");
  });

  test("a stream that ends gives its place to the one that was coming", () => {
    const { session, watch, play, report, names } = start();
    watch("a", "b");
    play("c");
    report("a", "ended");
    expect(names()).toEqual(["b", "c"]);
    expect(session.current!.value).toBe("c");
    report("c", "playing");
    expect(names()).toEqual(["b", "c"]);
  });

  test("what is open already comes to the front", () => {
    const { session, watch, play, names } = start();
    watch("a", "b");
    play("b");
    expect(names()).toEqual(["a", "b"]);
    expect(session.current!.value).toBe("b");
    play("a", true);
    expect(session.current!.value).toBe("a");
  });

  test("a video takes the whole screen", () => {
    const { watch, play, names } = start();
    watch("a", "b");
    play("1", false, "video");
    expect(names()).toEqual(["1"]);
  });

  test("a secondary stream that ends goes away, the last one stays", () => {
    const { session, watch, report, names, close } = start();
    watch("a", "b");
    report("b", "ended");
    expect(names()).toEqual(["a"]);
    expect(session.notice).toEqual({ what: "ended", name: "B" });
    report("a", "ended");
    expect(names()).toEqual(["a"]);
    expect(close).not.toHaveBeenCalled();
  });

  test("closing the last one closes the player", () => {
    const { session, watch, report, press, names, close } = start();
    watch("a", "b");
    press("do");
    session.focus.bar = session.bar.indexOf("multi");
    press("o");
    expect(session.panel).toBe("multi");
    press("ldo"); // the first one, then its button to close it
    expect(names()).toEqual(["b"]);
    press("b");
    expect(session.panel).toBe("");
    expect(close).not.toHaveBeenCalled();
    report("b", "ended");
    press("b");
    expect(close).toHaveBeenCalledOnce();
  });
});

describe("chat", () => {
  const over = { ...defaults.chat, x: 0, y: 0, width: 0.5, height: 0.9 };

  test("only of a channel, when shown", () => {
    const { session, play } = start({ chat: over }, true);
    expect(session.chat).toBeUndefined();
    play("1", false, "video");
    expect(session.chat).toBeUndefined();
  });

  test("never covers an advertisement", () => {
    const { session, play, report } = start({ chat: over }, true);
    play("a");
    for (const status of ["opening", "loading", "ad"] as const) {
      report("a", status);
      expect(session.chat).toBeUndefined();
    }
    report("a", "playing");
    expect(session.chat).toEqual({ x: 0, y: 0, width: 0.5, height: 0.9 });
    play("b"); // coming in the column, under no chat
    const coming = session.places.get(session.streams[1]!.id)!;
    expect(session.chat && overlap(session.chat, coming)).toBeFalsy();
  });

  test("beside, it shows even during an advertisement, next to it", () => {
    const { session, play } = start({ chat: { ...over, mode: "beside" } }, true);
    play("a");
    expect(overlap(session.chat!, session.places.get(session.main)!)).toBe(false);
  });
});

describe("keys", () => {
  test("others are left to the page", () => {
    const { session, watch } = start();
    watch("a");
    expect(session.press("x", false)).toBe(false);
    expect(session.press("Backspace", false)).toBe(true);
    expect(session.press(" ", false)).toBe(true);
  });

  test.each([["u", "lives"], ["l", "lives"], ["o", "bar"], ["d", "bar"]] as const)("%s opens the %s", (letter, panel) => {
    const { session, watch, press, refresh } = start();
    watch("a");
    press(letter);
    expect(session.panel).toBe(panel);
    expect(refresh).toHaveBeenCalledTimes(panel === "lives" ? 1 : 0);
  });

  test("left goes to the next one, right shows the chat", () => {
    const { session, watch, press } = start();
    watch("a", "b");
    press("l");
    expect(session.current!.value).toBe("b");
    press("r");
    expect(session.chatShown).toBe(true);
    press("r");
    expect(session.chatShown).toBe(false);
  });

  test("held OK and back do nothing", () => {
    const { session, watch, press, close } = start();
    watch("a");
    press("obul", true);
    expect(session.panel).toBe("");
    expect(close).not.toHaveBeenCalled();
  });

  test("the bar closes by itself", () => {
    const { session, watch, press } = start();
    watch("a");
    press("o");
    vi.advanceTimersByTime(8000);
    expect(session.panel).toBe("");
  });

  test("the list offers to watch, or to watch beside", () => {
    const { session, watch, press, names } = start();
    watch("a");
    press("u");
    expect(session.chosen?.login).toBe("b"); // the first that does not play
    press("o");
    expect(session.offers).toEqual(["watch", "beside"]);
    press("ro");
    expect(names()).toEqual(["a", "b"]);
    expect(session.panel).toBe("");
  });

  test("adding a stream leads to all the channels, unless there are four", () => {
    const { session, watch, press, add } = start();
    watch("a");
    press("o");
    expect(session.bar.slice(0, 2)).toEqual(["pause", "multi"]);
    press("ro");
    expect(session.panel).toBe("multi");
    expect(session.picked).toBeUndefined(); // on the tile that adds one
    press("o");
    expect(session.panel).toBe("");
    expect(add).toHaveBeenCalledOnce();
    watch("b", "c", "d");
    press("o");
    session.focus.bar = session.bar.indexOf("multi");
    press("orrrr");
    expect(session.multi.stream).toBe(3); // no tile to add one
  });

  test("Up again in the list leads to all the channels, Down closes it", () => {
    const { session, watch, press, add } = start();
    watch("a");
    press("u");
    press("uu", true); // still held
    expect(session.panel).toBe("lives");
    press("d");
    expect(session.panel).toBe("");
    expect(add).not.toHaveBeenCalled();
    press("uu");
    expect(session.panel).toBe("");
    expect(add).toHaveBeenCalledOnce();
    press("ouu"); // from the buttons too
    expect(add).toHaveBeenCalledTimes(2);
    watch("b", "c", "d");
    press("uu"); // the choice replaces one of the four
    expect(add).toHaveBeenCalledTimes(3);
    expect(session.notice).toBeUndefined();
  });

  test.each<Kind>(["video", "clip"])("Up twice leads to all the channels from a %s, that the choice replaces", (kind) => {
    const { session, play, report, press, names, add } = start();
    play("1", false, kind);
    report("1", "playing");
    press("uu");
    expect(session.panel).toBe("");
    expect(add).toHaveBeenCalledOnce();
    expect(names()).toEqual(["1"]);
    play("a");
    expect(names()).toEqual(["a"]);
  });

  test("OK pauses and resumes a video", () => {
    const { session, play, report, press, tell } = start();
    play("1", false, "video");
    report("1", "playing");
    press("o");
    expect(tell).toHaveBeenLastCalledWith(session.main, { do: "pause" });
    report("1", "paused");
    press("o");
    expect(tell).toHaveBeenLastCalledWith(session.main, { do: "play" });
    expect(session.panel).toBe("");
  });

  test("a controller: LT and RT go far, X pauses, Menu shows the bar", () => {
    const { session, play, report, tell, of } = start();
    play("1", false, "video");
    session.report(of("1").id, { status: "playing", position: 600, duration: 7200 });
    session.button("PageDown", false);
    expect(session.seeking).toBeTruthy();
    vi.advanceTimersByTime(5000);
    expect(tell).toHaveBeenCalledWith(of("1").id, { do: "seek", to: 720 });
    session.button("Erase", false);
    expect(tell).toHaveBeenLastCalledWith(of("1").id, { do: "pause" });
    report("1", "playing");
  });

  test("a controller: LB and RB go from one stream to the next, both ways round", () => {
    const { session, watch, names } = start();
    watch("a", "b", "c");
    const first = session.current?.value;
    session.button("NextTab", false);
    expect(session.current?.value).not.toBe(first);
    session.button("PreviousTab", false);
    expect(session.current?.value).toBe(first);
    expect(names()).toHaveLength(3);
    session.button("Menu", false);
    expect(session.panel).toBe("bar");
    session.button("Menu", false);
    expect(session.panel).toBe("");
  });

  test("seeking adds up, and asks once", () => {
    const { session, play, press, tell } = start();
    play("1", false, "video");
    session.report(session.main, { status: "playing", position: 100, duration: 200 });
    press("r");
    press("rr", true);
    session.report(session.main, { position: 101 }); // the player is late
    expect(session.current!.position).toBe(190);
    press("r", true);
    press("r", true);
    expect(session.current!.position).toBe(200);
    vi.advanceTimersByTime(699);
    expect(tell).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(tell.mock.calls).toEqual([[session.main, { do: "seek", to: 200 }]]);
    expect(session.seeking).toBe(false);
  });

  test("tunes the chat: moves, resizes and saves", () => {
    const { session, watch, press, save } = start({}, true);
    watch("a");
    press("o");
    session.focus.bar = session.bar.indexOf("tune");
    press("o");
    const { width, height, text, ground } = defaults.chat;
    press("ld");
    expect(session.settings.chat).toMatchObject({ x: 0.68, y: 0.08 });
    press("orr");
    expect(session.settings.chat.width).toBeCloseTo(width + 0.04);
    press("u");
    expect(session.settings.chat.height).toBeCloseTo(height - 0.04);
    press("ou");
    expect(session.settings.chat.text).toBe(text + 2);
    press("od");
    expect(session.settings.chat.ground).toBeCloseTo(ground - 0.1);
    expect(save).toHaveBeenLastCalledWith(session.settings);
    press("o");
    expect(session.panel).toBe("");
  });
});

describe("channels that are not followed", () => {
  test("are named from what the launcher tells, without joining the other lives", () => {
    const { session, watch } = start();
    session.others = [live("z"), live("gone")];
    watch("z");
    expect(session.nameOf(session.current)).toBe("Z");
    expect(session.infoOf("z")).toEqual(live("z"));
    expect(session.choices.map(({ login }) => login)).toEqual(["z", "a", "b", "c", "d", "e"]);
    expect(session.choices[0]!.live).toEqual(live("z"));
  });

  test("have only their login until then", () => {
    const { session, watch } = start();
    watch("z");
    expect(session.nameOf(session.current)).toBe("z");
    expect(session.infoOf("z")).toBeUndefined();
  });
});

describe("a break for advertisements", () => {
  test("is offered in the middle of a stream, not before it", () => {
    const { session, play, report } = start();
    play("a");
    report("a", "ad");
    expect(session.panel).toBe("");
    report("a", "playing");
    report("a", "ad");
    expect(session.panel).toBe("break");
    expect(session.breakActions).toEqual(["switch", "ads", "stay"]);
  });

  test("lets another channel be chosen while it goes on in the corner", () => {
    const { session, watch, report, press, add } = start();
    watch("a");
    report("a", "ad");
    press("o");
    expect(add).toHaveBeenCalledOnce();
    expect(session.panel).toBe("");
  });

  test("changes the sound of the advertisements without closing", () => {
    const { session, watch, report, press, save } = start({ ads: "low" });
    watch("a");
    report("a", "ad");
    press("ro");
    expect(session.settings.ads).toBe("off");
    expect(save).toHaveBeenCalledOnce();
    expect(session.panel).toBe("break");
  });

  test("goes away with the advertisement, without a greeting, or when nobody answers", () => {
    const { session, watch, report } = start();
    watch("a");
    vi.advanceTimersByTime(10_000);
    report("a", "ad");
    report("a", "playing");
    expect(session.panel).toBe("");
    expect(session.welcome).toBe(false);
    report("a", "ad");
    vi.advanceTimersByTime(15_000);
    expect(session.panel).toBe("");
  });

  test("never covers what is open, and only counts for the stream that is heard", () => {
    const { session, watch, report, press, of } = start();
    watch("a", "b");
    expect(session.main).toBe(of("a").id);
    report("b", "ad");
    expect(session.panel).toBe("");
    press("d");
    report("a", "ad");
    expect(session.panel).toBe("bar");
  });

  test("goes to the next stream when there are several", () => {
    const { session, watch, report, press, of } = start();
    watch("a", "b");
    report("a", "ad");
    vi.advanceTimersByTime(60_000);
    expect(session.panel).toBe("break"); // as long as it lasts
    expect(session.breakActions).toEqual(["next", "switch", "ads", "stay"]);
    press("o");
    expect(session.main).toBe(of("b").id);
    expect(session.panel).toBe("");
  });

  test("tells when it is over, and offers to return to the stream that was left", () => {
    const { session, watch, report, press, of } = start();
    watch("a", "b");
    vi.advanceTimersByTime(10_000);
    report("a", "ad");
    press("b"); // stays
    report("a", "playing");
    expect(session.notice).toEqual({ what: "adOver", name: "A" });
    report("a", "ad");
    press("o");
    report("a", "loading");
    expect(session.panel).toBe("");
    report("a", "playing");
    expect(session.panel).toBe("over");
    expect(session.returned!.value).toBe("a");
    press("o");
    expect(session.main).toBe(of("a").id);
    // One that was never in front says nothing.
    vi.advanceTimersByTime(10_000);
    report("b", "ad");
    report("b", "playing");
    expect([session.panel, session.notice]).toEqual(["", undefined]);
  });

  test("does not cover a panel to tell that it is over", () => {
    const { session, watch, report, press } = start();
    watch("a", "b");
    report("a", "ad");
    press("ou"); // to the other one, then the list
    report("a", "playing");
    expect(session.panel).toBe("lives");
    expect(session.notice?.what).toBe("adOver");
  });
});

describe("Back", () => {
  test("leaves a live stream playing, and closes what is over", () => {
    const { watch, report, press, leave, close } = start();
    watch("a");
    press("db"); // the buttons first
    expect(leave).not.toHaveBeenCalled();
    press("b");
    expect(leave).toHaveBeenCalledOnce();
    expect(close).not.toHaveBeenCalled();
    report("a", "ended");
    press("b");
    expect(leave).toHaveBeenCalledOnce();
    expect(close).toHaveBeenCalledOnce();
  });

  test("closes a video", () => {
    const { session, press, leave, close } = start();
    session.obey({ kind: "video", value: "1", beside: false });
    press("b");
    expect(leave).not.toHaveBeenCalled();
    expect(close).toHaveBeenCalledOnce();
  });
});

describe("the buttons", () => {
  test("go round, but not while an arrow is held", () => {
    const { session, watch, press } = start();
    watch("a");
    press("d");
    const last = session.bar.length - 1;
    press("l");
    expect(session.focus.bar).toBe(last);
    press("r");
    expect(session.focus.bar).toBe(0);
    press("lll", true);
    expect(session.focus.bar).toBe(0);
    press("r".repeat(20), true);
    expect(session.focus.bar).toBe(last);
  });

  test("the ring tells what the arrows do", () => {
    const { session, watch, press } = start();
    watch("a");
    expect(session.arrows).toEqual({ up: "lives", right: "chat", down: "options", left: undefined });
    watch("b");
    press("r");
    expect(session.arrows).toMatchObject({ right: "hide", left: "next" });
    press("d");
    expect(session.arrows).toEqual({ up: "lives", right: "after", down: "close", left: "before" });
    expect(session.ring!.y + session.ring!.height).toBeLessThan(0.78); // above the buttons
  });
});

describe("several streams", () => {
  test("one fills the screen while the others go on behind", () => {
    const { session, watch, play, report, press, of, save } = start();
    watch("a", "b");
    press("d");
    session.focus.bar = session.bar.indexOf("multi");
    press("oullll"); // the layouts, the first one
    press("o");
    expect(session.settings.layout).toBe("full");
    expect(save).toHaveBeenLastCalledWith(session.settings);
    expect(session.behind.map(({ value }) => value)).toEqual(["b"]);
    press("do"); // the second one
    expect(session.main).toBe(of("b").id);
    expect(session.behind.map(({ value }) => value)).toEqual(["a"]);
    play("c", true);
    report("c", "ad");
    expect(session.behind.map(({ value }) => value)).toEqual(["a"]); // c shows its advertisement
    report("c", "playing");
    expect(session.behind).toHaveLength(2);
  });

  test("OK again on the small pictures moves them", () => {
    const { session, watch, press } = start({ layout: "corner", corner: "bottom-right" });
    watch("a", "b");
    session.obey({ kind: "channel", value: "a", beside: false, do: "manage" });
    press("uo");
    expect(session.settings).toMatchObject({ layout: "corner" });
    expect(session.settings.corner).not.toBe("bottom-right");
    expect(session.panel).toBe("multi");
  });

  test("the launcher shows, manages and closes one", () => {
    const { session, watch, names, save } = start();
    const ask = (value: string, what: "full" | "close" | "manage") => session.obey({ kind: "channel", value, beside: false, do: what });
    watch("a", "b", "c");
    ask("b", "full");
    expect(session.current!.value).toBe("b");
    expect(session.behind).toHaveLength(2);
    expect(save).not.toHaveBeenCalled();
    ask("c", "manage");
    expect([session.panel, session.picked!.value]).toEqual(["multi", "c"]);
    ask("c", "close");
    ask("gone", "close");
    expect(names()).toEqual(["a", "b"]);
  });
});

describe("when the launcher shows something else", () => {
  const order = (what: "rest" | "wake" | "full", value = "") => ({ kind: "channel" as const, value, beside: false, do: what });

  test("every stream rests, then goes on, and nothing else changes", () => {
    const { session, watch, press, of, tell, names } = start();
    watch("a", "b");
    press("d");
    session.obey(order("rest"));
    expect(session.resting).toBe(true);
    for (const name of ["a", "b"]) expect(tell).toHaveBeenCalledWith(of(name).id, { do: "rest", resting: true });
    session.obey(order("wake"));
    for (const name of ["a", "b"]) expect(tell).toHaveBeenCalledWith(of(name).id, { do: "rest", resting: false });
    expect([names(), session.panel, session.resting]).toEqual([["a", "b"], "bar", false]);
  });

  test.each([["corner", "corner"], ["grid", "grid"], ["full", "grid"]] as const)("all of them share the screen again, from %s", (layout, wanted) => {
    const { session, watch, save } = start({ layout });
    watch("a", "b", "c");
    session.obey(order("full", "b"));
    session.obey({ ...order("full", "c"), do: "together" });
    expect([session.layout, session.behind.length, session.current!.value]).toEqual([wanted, 0, "c"]);
    session.obey({ ...order("full", "gone"), do: "together" });
    expect(session.streams).toHaveLength(3);
    expect(save).not.toHaveBeenCalled();
  });

  test("the layout chosen in the player is neither lost nor saved as another one", () => {
    const { session, watch, save, play, report } = start({ layout: "grid" });
    watch("a", "b");
    session.obey(order("full", "b"));
    expect([session.layout, session.behind.length]).toEqual(["full", 1]);
    session.press("ArrowDown", false);
    session.focus.bar = session.bar.indexOf("ads");
    session.press("Enter", false);
    expect(save).toHaveBeenLastCalledWith(expect.objectContaining({ layout: "grid" }));
    play("c", true);
    report("c", "playing");
    expect([session.layout, session.behind.length]).toEqual(["grid", 0]);
  });

  test.each<Status>(["ended", "blocked"])("choosing again a stream that is %s starts it again", (status) => {
    const { play, watch, report, of, tell } = start();
    watch("a");
    report("a", status);
    play("a");
    expect(tell).toHaveBeenLastCalledWith(of("a").id, { do: "retry" });
  });
});

describe("the code for a phone", () => {
  test("stays until OK or Back, on a channel only", () => {
    const { session, watch, press, play, report } = start();
    watch("a");
    for (const key of ["o", "b"]) {
      press("o");
      session.focus.bar = session.bar.indexOf("phone");
      press("o");
      vi.advanceTimersByTime(60_000);
      press("lrud");
      expect(session.panel).toBe("phone");
      press(key);
      expect(session.panel).toBe("");
    }
    play("1", false, "video");
    report("1", "playing");
    expect(session.bar).not.toContain("phone");
  });
});

describe("quality", () => {
  const qualities = [{ quality: "auto" as const, name: "" }, { quality: "best" as const, name: "1080p60" }, { quality: 720, name: "720p60" }, { quality: 480, name: "480p" }];

  test("is offered once Twitch tells what it has, and OK goes through it", () => {
    const { session, watch, of, press, save } = start();
    watch("a");
    expect(session.bar).not.toContain("quality");
    session.report(of("a").id, { qualities });
    press("d");
    session.focus.bar = session.bar.indexOf("quality");
    const seen = [...qualities].map(() => (press("o"), session.settings.quality));
    expect(seen).toEqual(["best", 720, 480, "auto"]);
    expect(save).toHaveBeenCalledTimes(4);
    expect(session.panel).toBe("bar");
  });

  test("shows the nearest one when the channel has not the one chosen", () => {
    const { session, watch, of } = start({ quality: 900 });
    watch("a");
    session.report(of("a").id, { qualities });
    expect(session.quality!.name).toBe("720p60");
  });
});

describe("a click for Twitch", () => {
  const ask = (session: Session, id: number, asking = true) => session.report(id, { asking });

  test("goes to the stream that asks, at the same place", () => {
    const { session, watch, of, press } = start();
    watch("a");
    expect(session.asked(0.5, 0.6)).toBeUndefined();
    ask(session, of("a").id);
    expect(session.asked(0.5, 0.6)).toEqual({ id: of("a").id, x: 0.5, y: 0.6 });
    press("d"); // the buttons are above it
    expect(session.asked(0.5, 0.6)).toBeUndefined();
    press("b");
    ask(session, of("a").id, false);
    expect(session.asked(0.5, 0.6)).toBeUndefined();
  });

  test("goes to the one on top, inside its picture", () => {
    const { session, watch, of } = start({ layout: "corner" });
    watch("a", "b");
    const small = session.streams.find(({ id }) => id !== session.main)!;
    const { x, y, width, height } = session.places.get(small.id)!;
    const middle = [x + width / 2, y + height / 2] as const;
    ask(session, session.main);
    expect(session.asked(...middle)).toBeUndefined(); // the small one covers it, and asks nothing
    ask(session, small.id);
    const asked = session.asked(...middle)!;
    expect(asked.id).toBe(small.id);
    expect(asked.x).toBeCloseTo(0.5);
    expect(asked.y).toBeCloseTo(0.5);
    expect(of("a")).toBeDefined();
  });

  test("never goes to one that is hidden", () => {
    const { session, watch } = start({ layout: "full" });
    watch("a", "b");
    ask(session, session.streams.find(({ id }) => id !== session.main)!.id);
    expect(session.asked(0.5, 0.5)).toBeUndefined();
  });
});
