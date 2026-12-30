import { describe, expect, test, vi } from "vitest";
import { languages } from "../../i18n";
import type { Direction } from "../../layouts";
import type { Channel, LiveStream, Page, TwitchApi } from "./api";
import { Feed, maxItems } from "./feed.svelte";
import { TwitchPages, type ChatPage } from "./pages.svelte";
import { twitchLanguages, twitchTextsFor } from "./texts";
import { buildPages, neededSide, buildTyping, duration } from "./view";

const stream = (i: number, more: Partial<LiveStream> = {}): LiveStream => ({
  channelId: String(i), login: `c${i}`, name: `C${i}`, title: `Title ${i}`, game: "Chess", gameId: "9", viewers: 1000 * i,
  thumbnail: "", language: "fr", started: 0, tags: [], labels: [], mature: false, ...more,
});
const range = (from: number, to: number) => Array.from({ length: to - from }, (_, i) => stream(from + i));
const page = <T>(items: T[], cursor = ""): Page<T> => ({ items, cursor, total: 0 });
const channel = (login: string, more: Partial<Channel> = {}): Channel => ({
  id: login.slice(1), login, name: login, description: "", avatar: "", offlineImage: "", title: "", game: "Chess", gameId: "9",
  mature: false, followed: false, live: stream(Number(login.slice(1))), ...more,
});

function fake(more: Partial<TwitchApi> = {}) {
  return {
    streams: vi.fn<TwitchApi["streams"]>(async (_, cursor) => page(range(Number(cursor), Number(cursor) + 30), String(Number(cursor) + 30))),
    categories: vi.fn<TwitchApi["categories"]>(async () => page([{ id: "9", name: "Chess", boxArt: "" }])),
    search: vi.fn<TwitchApi["search"]>(async () => ({
      channels: [{ id: "1", login: "c1", name: "C1", avatar: "", live: true, title: "", game: "" }],
      categories: [{ id: "9", name: "Chess", boxArt: "" }],
    })),
    followed: vi.fn<TwitchApi["followed"]>(async () => page([{ id: "4", login: "c4", name: "C4", avatar: "", live: null }])),
    channel: vi.fn<TwitchApi["channel"]>(async (login) => channel(login)),
    videos: vi.fn<TwitchApi["videos"]>(async () => page([{ id: "v1", title: "V", thumbnail: "", published: 0, seconds: 90, views: 2 }])),
    clips: vi.fn<TwitchApi["clips"]>(async () => page([{ id: "k1", title: "K", creator: "x", thumbnail: "", created: 0, seconds: 9, views: 2 }])),
    say: vi.fn<TwitchApi["say"]>(async () => ""),
    play: vi.fn<TwitchApi["play"]>(async () => {}),
    playBeside: vi.fn<TwitchApi["playBeside"]>(async () => {}),
    ...more,
  };
}

const keys: Record<string, [string, Direction?]> = {
  l: ["ArrowLeft", "left"], r: ["ArrowRight", "right"], u: ["ArrowUp", "up"], d: ["ArrowDown", "down"], o: ["Enter"], b: ["Escape"],
};
/** Whether the player is open. */
let playing = false;
/** Whether what is chosen goes beside. */
let adding = false;
let shown: string[] = [];
/** Whether it replaces what plays instead. */
let replacing = false;
let leaving = false;
const settle = () => new Promise((done) => setTimeout(done));

function start(more: Partial<TwitchApi> = {}, following = range(1, 8)) {
  const api = fake(more);
  const home = vi.fn();
  const signIn = vi.fn();
  const above = vi.fn();
  const pages = new TwitchPages({ api, playing: () => playing, adding: () => adding, replacing: () => replacing, leaving: () => leaving, shown: () => shown, home, above, signIn, keyboard: () => "azerty", dictate: (write) => write("salut") });
  pages.follow(following);
  pages.reset();
  const press = async (letters: string, repeat = false) => {
    for (const letter of letters) {
      if (letter === "h") {
        pages.hold();
        await settle();
        continue;
      }
      const [key, direction] = keys[letter]!;
      pages.press({ key, repeat }, direction);
      await settle();
    }
  };
  const view = (language = "fr") => buildPages(pages, 0, "", languages[language]!, twitchTextsFor(language));
  return { api, home, above, signIn, pages, press, view };
}

/** Promises answered by hand. */
function later<T>() {
  const answers: { resolve: (value: T) => void; reject: (error: Error) => void }[] = [];
  return { answers, ask: () => new Promise<T>((resolve, reject) => answers.push({ resolve, reject })) };
}

describe("navigation", () => {
  test("Up leaves from the tabs only, and says whether it is held", async () => {
    const { above, press, pages } = start();
    await press("du");
    expect(above).not.toHaveBeenCalled();
    await press("u");
    expect(pages.onTabs).toBe(true);
    expect(above).not.toHaveBeenCalled();
    await press("u", true);
    await press("u");
    expect(above.mock.calls.map(([event]) => event.repeat)).toEqual([true, false]);
  });

  test("OK plays a stream, OK held opens its page, before anything has loaded", () => {
    const { api, pages, view } = start({ channel: () => new Promise(() => {}) });
    expect(view().grid!.hint).toBeTruthy();
    pages.press({ key: "Enter", repeat: false });
    pages.press({ key: "Enter", repeat: true }); // still held
    expect(api.play).toHaveBeenCalledExactlyOnceWith("channel", "c1");
    expect(pages.page).toBeUndefined();
    pages.hold();
    pages.hold(); // told twice
    expect(pages.stack.map(({ kind }) => kind)).toEqual(["channel"]);
    pages.press({ key: "Enter", repeat: false });
    expect(api.play).toHaveBeenCalledTimes(2);
  });

  test("adds a stream to the one that plays, if there is one", async () => {
    const { api, pages, press, view } = start();
    await press("h");
    expect(view().channel!.actions.map(({ id }) => id)).not.toContain("beside");
    await press("b");
    playing = true;
    await press("hro");
    playing = false;
    expect(api.playBeside).toHaveBeenCalledWith("c1");
    expect(api.play).not.toHaveBeenCalled();
    expect(pages.page?.kind).toBe("channel");
  });

  test("while adding, OK puts a stream beside and Back returns to the player", async () => {
    adding = playing = true;
    const { api, home, press, view } = start();
    expect(view().adding!.hints.map(({ button }) => button)).toHaveLength(2);
    await press("o");
    await press("ho"); // its page offers the same first
    expect(vi.mocked(api.playBeside).mock.calls).toEqual([["c1"], ["c1"]]);
    expect(api.play).not.toHaveBeenCalled();
    await press("bb");
    expect(home).toHaveBeenCalledOnce();
    adding = playing = false;
    expect(view().adding).toBeUndefined();
  });

  test("while adding, OK replaces what nothing can go next to, and the line says so", async () => {
    adding = playing = true;
    const { api, home, press, view } = start();
    const beside = view().adding!;
    replacing = true;
    const instead = view().adding!;
    expect(instead.title).not.toBe(beside.title);
    expect(instead.hints.map(({ label }) => label)).toEqual(["Regarder à la place", "Revenir à la lecture"]);
    await press("o");
    await press("h");
    expect(view().channel!.actions[0]!.id).toBe("watch");
    expect(view().channel!.actions.map(({ id }) => id)).not.toContain("beside");
    await press("obb");
    adding = playing = replacing = false;
    expect(vi.mocked(api.play).mock.calls).toEqual([["channel", "c1"], ["channel", "c1"]]);
    expect(api.playBeside).not.toHaveBeenCalled();
    expect(home).toHaveBeenCalledOnce();
  });

  test("after Back in the player, OK watches instead and Back closes it", async () => {
    adding = playing = replacing = leaving = true;
    const { api, home, press, view } = start();
    expect(view().adding!.hints.map(({ label }) => label)).toEqual(["Regarder à la place", "Fermer le direct"]);
    await press("o");
    await press("h"); // its page still offers to put it beside, after
    expect(view().channel!.actions.slice(0, 2).map(({ id }) => id)).toEqual(["watch", "beside"]);
    await press("bb");
    adding = playing = replacing = leaving = false;
    expect(vi.mocked(api.play).mock.calls).toEqual([["channel", "c1"]]);
    expect(home).toHaveBeenCalledOnce();
  });

  test("on a channel that plays, OK says that it makes it large, and Back that it goes back", async () => {
    adding = playing = replacing = leaving = true;
    shown = ["c1"];
    const { press, view } = start();
    expect(view().adding!.hints[0]!.label).toBe("Mettre en grand");
    await press("r");
    expect(view().adding!.hints[0]!.label).toBe("Regarder à la place");
    adding = playing = replacing = leaving = false;
    shown = [];
  });

  test("a small picture above the page leaves the side of the focus", async () => {
    const { pages, press, view } = start({}, range(0, 9));
    expect(neededSide(view())).toBe("");
    await press("dd"); // the last row is the second one shown
    expect(neededSide(view())).toBe("left");
    await press("r");
    expect(neededSide(view())).toBe("");
    await press("r");
    expect(neededSide(view())).toBe("right");
    pages.point(0, -1);
    expect(neededSide(view())).toBe("");
  });

  test("goes through the tabs, and asks only for the one shown", async () => {
    const { api, pages, press } = start();
    expect(api.streams).not.toHaveBeenCalled();
    await press("u");
    expect(pages.onTabs).toBe(true);
    await press("r");
    expect(pages.tab).toBe("live");
    expect(api.streams).toHaveBeenCalledTimes(1);
    expect(api.categories).not.toHaveBeenCalled();
    expect(pages.onTabs).toBe(true); // although the list arrived
    await press("d");
    expect(pages.onTabs).toBe(false);
    await press("du");
    expect(pages.onTabs).toBe(false);
    await press("url");
    expect(pages.tab).toBe("live");
    await press("rroo");
    expect(pages.page?.kind).toBe("channel");
    expect(pages.tab).toBe("channels");
  });

  test("Back pops a page, then leaves, and holding it does not", async () => {
    const { home, pages, press } = start();
    await press("hro");
    expect(pages.page?.kind).toBe("chat");
    await press("b");
    await press("b", true);
    expect(pages.page?.kind).toBe("channel");
    await press("b");
    expect(pages.page).toBeUndefined();
    expect(home).not.toHaveBeenCalled();
    await press("b");
    expect(home).toHaveBeenCalledOnce();
  });

  test("goes from a channel to its category, videos and clips", async () => {
    const { api, pages, press } = start();
    await press("h");
    await press("do");
    expect(api.play).toHaveBeenLastCalledWith("video", "v1");
    await press("do");
    expect(api.play).toHaveBeenLastCalledWith("clip", "k1");
    await press("uurro");
    expect(pages.page).toMatchObject({ kind: "category", category: { id: "9", name: "Chess" } });
    expect(api.streams).toHaveBeenLastCalledWith("9", "");
  });

  test("skips an empty row", async () => {
    const { api, press } = start({ videos: async () => page([]) });
    await press("hdo");
    expect(api.play).toHaveBeenCalledWith("clip", "k1");
    await press("uo");
    expect(api.play).toHaveBeenLastCalledWith("channel", "c1");
  });

  test("the mouse points at tabs, tiles and actions", async () => {
    const { api, pages, press } = start();
    pages.point(3, 0);
    await press("h");
    expect(api.channel).toHaveBeenCalledWith("c4");
    pages.point(1, 0);
    await press("o");
    expect(pages.page?.kind).toBe("chat");
    pages.point(2, 1);
    expect(pages.entry?.place).toEqual({ row: 1, column: 2 });
    pages.reset();
    pages.point(2, -1);
    expect(pages.tab).toBe("categories");
    await settle();
    await press("oo");
    expect(pages.page?.kind).toBe("category");
  });

  test("says when playing fails, until the next press", async () => {
    const { view, press } = start({ play: () => Promise.reject(new Error()) });
    await press("o");
    expect(view().note).toBe(twitchLanguages["fr"]!.playFailed);
    await press("r");
    expect(view().note).toBe("");
  });
});

describe("live followed channels", () => {
  test("the focus stays on a channel, not on a place", async () => {
    const { pages, press } = start();
    pages.follow([stream(9), ...range(1, 8)]);
    expect(pages.following.current?.login).toBe("c1");
    await press("rd");
    expect(pages.following.current?.login).toBe("c5");
    pages.follow([stream(5), stream(1), stream(5)]);
    expect(pages.following.items).toHaveLength(2);
    expect(pages.following.current?.login).toBe("c5");
    // It ends: the focus goes next to it, and stays there when it is back.
    pages.follow([stream(1), stream(2)]);
    const next = pages.following.current?.login;
    pages.follow([stream(5), stream(1), stream(2)]);
    expect(pages.following.current?.login).toBe(next);
  });

  test("nobody live leaves the focus on the tabs", () => {
    const { pages, view } = start({}, []);
    expect(pages.onTabs).toBe(true);
    expect(view().message?.title).toBe(languages["fr"]!.twitch.nobody);
    pages.follow([stream(1)]);
    expect(pages.onTabs).toBe(false);
    pages.follow(null);
    expect(pages.onTabs).toBe(true);
  });
});

describe("lists", () => {
  test("ask for the next page before the end, without duplicates", async () => {
    const { api, pages, press, view } = start({
      streams: vi.fn<TwitchApi["streams"]>(async (_, cursor) => (cursor ? page(range(25, 60)) : page(range(0, 30), "x"))),
    });
    await press("urd");
    expect(api.streams).toHaveBeenCalledTimes(1);
    await press("dddd");
    expect(api.streams).toHaveBeenCalledTimes(2);
    expect(api.streams).toHaveBeenLastCalledWith("", "x");
    expect(pages.live.items).toHaveLength(60);
    await press("d".repeat(30));
    expect(api.streams).toHaveBeenCalledTimes(2);
    expect(pages.live.index).toBe(57);
    expect(view().grid!.tiles.length).toBeLessThanOrEqual(18);
    expect(view().grid!.tiles.some(({ index }) => index === 57)).toBe(true);
  });

  test("stop at some point", async () => {
    const endless = new Feed<LiveStream>(({ login }) => login, async (cursor) => page(range(Number(cursor), Number(cursor) + 100), String(Number(cursor) + 100)));
    for (let i = 0; i < 10; i++) await endless.more();
    expect(endless.items).toHaveLength(maxItems);
    const fetch = vi.fn(async () => page(range(0, 5), "same"));
    const circle = new Feed<LiveStream>(({ login }) => login, fetch);
    for (let i = 0; i < 20; i++) await circle.more();
    expect(circle.items).toHaveLength(5);
    expect(fetch.mock.calls.length).toBeLessThan(8);
  });

  test("retry with OK, or further down", async () => {
    let broken = true;
    const { api, pages, press, view } = start({
      streams: vi.fn<TwitchApi["streams"]>(async (_, cursor) => {
        if (broken) throw new Error();
        return page(cursor ? range(6, 12) : range(0, 6), cursor ? "" : "x");
      }),
    });
    await press("ur");
    expect(view().message?.action?.label).toBe(languages["fr"]!.retry);
    expect(api.streams).toHaveBeenCalledTimes(1); // not by itself
    broken = false;
    await press("o");
    expect(pages.live.items).toHaveLength(12);
    pages.reset();
    vi.mocked(api.streams).mockImplementation(async (_, cursor) => {
      if (cursor && broken) throw new Error();
      return page(cursor ? range(6, 12) : range(0, 6), cursor ? "" : "x");
    });
    broken = true;
    await press("urd");
    expect(view().note).toBe(twitchLanguages["fr"]!.moreFailed);
    broken = false;
    await press("d");
    expect(pages.live.items).toHaveLength(12);
  });

  test("a late answer changes nothing elsewhere", async () => {
    const { answers, ask } = later<Page<LiveStream>>();
    const details = later<Channel>();
    const { pages, press, view } = start({ streams: ask, channel: details.ask });
    await press("ur");
    pages.reset();
    answers[0]!.resolve(page(range(0, 30), "x"));
    await settle();
    expect(pages.tab).toBe("following");
    expect(pages.live.items).toHaveLength(0);
    expect(answers).toHaveLength(1);
    await press("hb");
    await press("rh");
    details.answers[0]!.resolve(channel("c1", { title: "Late" }));
    await settle();
    expect(view().title).toBe("C2");
    expect(view().channel?.title).toBe("Title 2");
  });

  test("a tab seen long ago starts over", async () => {
    const { api, press } = start();
    await press("urlr");
    expect(api.streams).toHaveBeenCalledTimes(1);
    const clock = vi.spyOn(Date, "now").mockReturnValue(Date.now() + 600_000);
    await press("lr");
    clock.mockRestore();
    expect(api.streams).toHaveBeenCalledTimes(2);
  });
});

describe("channel", () => {
  test("a failure leaves what is known, and can be retried", async () => {
    const answer = vi.fn<TwitchApi["channel"]>().mockRejectedValueOnce(new Error()).mockResolvedValue(channel("c1", { description: "Hello" }));
    const { view, press } = start({ channel: answer });
    await press("h");
    expect(view().note).toBeTruthy();
    expect(view().channel!.actions.map(({ id }) => id)).toEqual(["watch", "chat", "category", "retry"]);
    await press("rrro");
    expect(view()).toMatchObject({ note: "", channel: { description: "Hello", focused: 0 } });
  });

  test("the focus does not leave a stream that a list says is over", async () => {
    const { api, press, view } = start({ channel: async (login) => channel(login, { live: null }) });
    await press("ho");
    expect(view().channel!.actions[0]!.id).toBe("watch");
    expect(api.play).toHaveBeenCalledWith("channel", "c1");
  });

  test("a channel that is not live has no direct to watch", async () => {
    const { press, view } = start({ channel: async (login) => channel(login, { live: null, mature: true }) });
    await press("urrrdo");
    expect(view().channel).toMatchObject({ live: false, state: "Hors ligne", warning: expect.stringMatching(/./) });
    expect(view().channel!.actions[0]!.id).toBe("chat");
  });
});

describe("search", () => {
  test("types, finds, and comes back to correct", async () => {
    const { api, pages, press } = start();
    await press("urrrr");
    await press("d");
    pages.entry!.type("c");
    await press("o");
    expect(api.search).not.toHaveBeenCalled();
    expect(pages.page).toMatchObject({ kind: "search", short: true });
    pages.entry!.type("1");
    await press("o");
    expect(api.search).toHaveBeenCalledWith("c1");
    expect(pages.entry).toBeUndefined();
    await press("do");
    expect(pages.page?.kind).toBe("category");
    await press("buo");
    expect(pages.page?.kind).toBe("channel");
    await press("bb");
    expect(pages.entry?.value).toBe("c1");
  });

  test("opens spoken results directly, to be corrected when there are none", async () => {
    const { pages, press, view, home } = start({ search: async () => ({ channels: [], categories: [] }) });
    await press("oro"); // even from the chat
    pages.search(" zerator ");
    await settle();
    expect(view()).toMatchObject({ title: "« zerator »", message: { title: twitchLanguages["fr"]!.search.none } });
    await press("o");
    expect(pages.entry?.value).toBe("zerator");
    await press("bb");
    expect(home).toHaveBeenCalledOnce();
  });

  test("a failed search is retried with OK", async () => {
    const search = vi.fn<TwitchApi["search"]>().mockRejectedValueOnce(new Error()).mockResolvedValue({ channels: [], categories: [{ id: "9", name: "Chess", boxArt: "" }] });
    const { pages, press, view } = start({ search });
    pages.search("chess");
    await settle();
    await press("o");
    expect(view().rows).toMatchObject([{ id: 1, focused: 0 }]); // the empty row is left out
    await press("o");
    expect(pages.page?.kind).toBe("category");
  });
});

describe("chat", () => {
  async function chatting(say: TwitchApi["say"]) {
    const all = start({ say: vi.fn(say) });
    await all.press("hro");
    const typing = (language = "fr") => buildTyping(all.pages, 0, languages[language]!, twitchTextsFor(language));
    return { ...all, typing, chat: all.pages.page as ChatPage };
  }
  const refusals = ["forbidden", "slow_mode", "followers_only_mode", "subs_only_mode", "emote_only_mode", "msg_duplicate", "msg_rejected", "unknown", "constructor"];

  test("sends, says so, and is ready for the next message", async () => {
    const { api, pages, press, typing } = await chatting(async () => "");
    pages.entry!.write("bonjour");
    await press("o");
    expect(api.say).toHaveBeenCalledWith("1", "bonjour");
    expect(typing()).toMatchObject({ value: "", alert: false, message: twitchLanguages["fr"]!.chat.sent });
    pages.entry!.type("a");
    expect(typing().message).toBe(twitchLanguages["fr"]!.chat.hint);
  });

  test("does not send nothing, nor twice", async () => {
    const { answers, ask } = later<string>();
    const { api, pages, press, chat } = await chatting(ask);
    pages.entry!.write(" ");
    await press("o");
    expect(chat.state).toBe("empty");
    pages.entry!.write("x");
    await press("oo");
    pages.entry!.type("y");
    expect(api.say).toHaveBeenCalledTimes(1);
    expect(pages.entry!.value.trim()).toBe("x");
    answers[0]!.reject(new Error());
    await settle();
    expect(chat.state).toBe("failed");
    expect(pages.entry!.value.trim()).toBe("x");
  });

  test.each(refusals)("words %s and keeps the message", async (refusal) => {
    const { pages, press, typing } = await chatting(async () => refusal);
    pages.entry!.write("x");
    await press("o");
    for (const language of Object.keys(languages)) expect(typing(language)).toMatchObject({ alert: true, value: "x", message: expect.stringMatching(/\.$/) });
  });

  test("offers to sign in again", async () => {
    const { pages, press, signIn, view } = await chatting(async () => "sign-in");
    pages.entry!.write("x");
    await press("o");
    expect(pages.entry).toBeUndefined();
    expect(view().message?.action?.label).toBe(twitchLanguages["fr"]!.chat.signIn);
    await press("b");
    expect(pages.entry?.value).toBe("x");
    await press("oo");
    expect(signIn).toHaveBeenCalledOnce();
  });

  test("dictates in the line being typed", async () => {
    const { pages, press } = await chatting(async () => "");
    await press("ddddro");
    expect(pages.entry!.value).toBe("salut");
  });
});

describe("words", () => {
  const leaves = (value: unknown, path = ""): [string, unknown][] =>
    value && typeof value === "object" ? Object.entries(value).flatMap(([key, inner]) => leaves(inner, `${path}.${key}`)) : [[path, value]];

  test("every language of the launcher has them all", () => {
    expect(Object.keys(twitchLanguages)).toEqual(Object.keys(languages));
    const reference = leaves(twitchLanguages["fr"]).map(([path]) => path);
    for (const texts of Object.values(twitchLanguages)) {
      expect(leaves(texts).map(([path]) => path)).toEqual(reference);
      for (const [path, text] of leaves(texts)) {
        if (typeof text === "function") expect(String(text("2", "2")), path).toMatch(/2/);
        else expect(text, path).toMatch(/\S/);
      }
    }
  });

  test("durations", () => {
    expect([9, 90, 3599.6, 7265].map(duration)).toEqual(["0:09", "1:30", "1:00:00", "2:01:05"]);
  });
});
