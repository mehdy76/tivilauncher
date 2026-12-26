import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { cutEmotes, followChat, readLine, type ChatMessage } from "./irc";

const image = (id: string) => `https://static-cdn.jtvnw.net/emoticons/v2/${id}/default/dark/2.0`;
const privmsg = (text: string, tags = "id=1") => `@${tags} :bob!bob@bob.tmi.twitch.tv PRIVMSG #chan :${text}`;
const message = (line: string) => (readLine(line) as { message: ChatMessage }).message;

describe("readLine", () => {
  test("a message with escaped tags", () => {
    expect(message(privmsg("salut : toi", "id=a;display-name=B\\sob\\:\\\\;color=#1a2B3c"))).toEqual({
      id: "a", login: "bob", name: "B ob;\\", color: "#1a2B3c", action: false, pieces: [{ text: "salut : toi" }],
    });
    expect(message(privmsg("x", "display-name=")).name).toBe("bob");
  });

  test.each(["", "red", "#12345", "#1234567", "#gggggg"])("colour %j is left out", (color) => {
    expect(message(privmsg("x", `color=${color}`)).color).toBe("");
  });

  test("emotes are counted in characters, not in UTF-16", () => {
    expect(message(privmsg("😀 Kappa 😀", "emotes=25:2-6")).pieces).toEqual([
      { text: "😀 " }, { text: "Kappa", image: image("25") }, { text: " 😀" },
    ]);
  });

  test("/me", () => {
    expect(message(privmsg("\x01ACTION dit Kappa\x01", "emotes=25:4-8"))).toMatchObject({
      action: true, pieces: [{ text: "dit " }, { text: "Kappa", image: image("25") }],
    });
  });

  test.each([
    ["@ban-duration=1 :tmi.twitch.tv CLEARCHAT #chan :bob", { kind: "clear", login: "bob" }],
    [":tmi.twitch.tv CLEARCHAT #chan", { kind: "clear" }],
    ["@login=bob;target-msg-id=m1 :tmi.twitch.tv CLEARMSG #chan :x", { kind: "clear", id: "m1" }],
    ["PING :tmi.twitch.tv", { kind: "ping", text: ":tmi.twitch.tv" }],
    [":tmi.twitch.tv RECONNECT", { kind: "reconnect" }],
    [":tmi.twitch.tv 001 justinfan1 :Welcome", undefined],
    [":bob!bob@bob JOIN #chan", undefined],
    ["@msg-id=x :tmi.twitch.tv NOTICE #chan :no", undefined],
    ["", undefined],
  ])("%j", (line, event) => {
    expect(readLine(line)).toEqual(event);
  });
});

describe("cutEmotes", () => {
  test.each([
    ["ab", "", ["ab"]],
    ["", "25:0-4", []],
    ["a b a", "1:0-0,4-4/2:2-2", ["[1]a", " ", "[2]b", " ", "[1]a"]],
    ["abcd", "1:0-2/2:1-3", ["[1]abc", "d"]], // overlapping
    ["abc", "1:1-9/2:2-1/a.b:0-0/3:a-b", ["abc"]], // wrong places and names
  ])("%j %j", (text, emotes, pieces) => {
    const short = cutEmotes(text, emotes).map((piece) => ("image" in piece ? `[${piece.image.split("/")[5]}]` : "") + piece.text);
    expect(short).toEqual(pieces);
  });
});

class Socket {
  static all: Socket[] = [];
  sent: string[] = [];
  onopen = () => {};
  onmessage = (_: { data: string }) => {};
  onclose = () => {};
  constructor(readonly url: string) {
    Socket.all.push(this);
  }
  send(text: string) {
    this.sent.push(text);
  }
  close() {
    this.onclose();
  }
  say(...lines: string[]) {
    this.onmessage({ data: lines.join("\r\n") + "\r\n" });
  }
}

describe("followChat", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.stubGlobal("WebSocket", Socket);
    Socket.all = [];
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  function start() {
    const show = vi.fn<(messages: ChatMessage[], connected: boolean) => void>();
    const stop = followChat("chan", show);
    const socket = () => Socket.all.at(-1)!;
    const shown = () => {
      vi.advanceTimersByTime(250);
      const [messages, connected] = show.mock.lastCall!;
      return { ids: messages.map(({ id }) => id), connected };
    };
    return { show, stop, socket, shown };
  }
  const from = (login: string, id: string) => `@id=${id} :${login}!x PRIVMSG #chan :hi`;

  test("joins, answers pings, keeps the last 60 and obeys moderation", () => {
    const { socket, shown } = start();
    socket().onopen();
    expect(socket().sent).toEqual([expect.stringMatching(/^CAP REQ/), expect.stringMatching(/^NICK justinfan\d+$/), "JOIN #chan"]);
    socket().say("PING :t");
    expect(socket().sent.at(-1)).toBe("PONG :t");
    socket().say(...Array.from({ length: 61 }, (_, i) => from("a", `${i}`)));
    expect(shown().ids).toEqual(Array.from({ length: 60 }, (_, i) => `${i + 1}`));
    socket().say(":t CLEARCHAT #chan", from("a", "x"), from("b", "y"), from("a", "z"));
    expect(shown().ids).toEqual(["x", "y", "z"]);
    socket().say("@target-msg-id=z :t CLEARMSG #chan :hi");
    expect(shown().ids).toEqual(["x", "y"]);
    socket().say(":t CLEARCHAT #chan :a");
    expect(shown().ids).toEqual(["y"]);
  });

  test("comes back, later each time, until stopped", () => {
    const { show, stop, socket, shown } = start();
    socket().onopen();
    socket().say(":t RECONNECT");
    expect(shown().connected).toBe(false);
    vi.advanceTimersByTime(750);
    expect(Socket.all).toHaveLength(2);
    socket().onclose();
    vi.advanceTimersByTime(1999);
    expect(Socket.all).toHaveLength(2);
    vi.advanceTimersByTime(1);
    expect(Socket.all).toHaveLength(3);
    const calls = show.mock.calls.length;
    stop();
    vi.advanceTimersByTime(60_000);
    expect(Socket.all).toHaveLength(3);
    expect(show.mock.calls).toHaveLength(calls);
  });
});
