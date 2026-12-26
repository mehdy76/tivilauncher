// The chat as Twitch gives it to anybody who reads, without an account: IRC in a
// WebSocket. See https://dev.twitch.tv/docs/chat/irc/

export type Piece = { text: string } | { text: string; image: string };

export interface ChatMessage {
  id: string;
  login: string;
  name: string;
  /** "#rrggbb", or empty. */
  color: string;
  pieces: Piece[];
  /** "/me": the message is about its author. */
  action: boolean;
}

export type ChatEvent =
  | { kind: "message"; message: ChatMessage }
  /** Moderation. Without anything, the whole chat. */
  | { kind: "clear"; login?: string; id?: string }
  | { kind: "ping"; text: string }
  | { kind: "reconnect" };

const unescaped: Record<string, string> = { "\\s": " ", "\\:": ";", "\\\\": "\\", "\\r": "", "\\n": "" };

function readTags(text: string): Map<string, string> {
  return new Map(
    text.split(";").map((tag) => {
      const at = tag.indexOf("=");
      return [tag.slice(0, at), tag.slice(at + 1).replace(/\\[s:\\rn]/g, (code) => unescaped[code]!)];
    }),
  );
}

/** Cuts a message where its emotes are, given as "25:0-4,12-16/1902:6-10" in characters. */
export function cutEmotes(text: string, emotes: string): Piece[] {
  const characters = [...text];
  const found = emotes
    .split("/")
    .flatMap((emote) => {
      const [id = "", places = ""] = emote.split(":");
      return /^\w+$/.test(id) ? places.split(",").map((place) => [id, ...place.split("-").map(Number)] as [string, number, number]) : [];
    })
    .filter(([, from, to]) => from >= 0 && to >= from && to < characters.length)
    .sort((a, b) => a[1] - b[1]);
  const pieces: Piece[] = [];
  let at = 0;
  for (const [id, from, to] of found) {
    if (from < at) continue;
    if (from > at) pieces.push({ text: characters.slice(at, from).join("") });
    pieces.push({ text: characters.slice(from, to + 1).join(""), image: `https://static-cdn.jtvnw.net/emoticons/v2/${id}/default/dark/2.0` });
    at = to + 1;
  }
  if (at < characters.length) pieces.push({ text: characters.slice(at).join("") });
  return pieces;
}

export function readLine(line: string): ChatEvent | undefined {
  const [, tagText = "", login = "", command = "", rest = ""] = /^(?:@(\S+) )?(?::([^\s!]+)\S* )?(\S+) ?(.*)$/s.exec(line) ?? [];
  if (command === "PING") return { kind: "ping", text: rest };
  if (command === "RECONNECT") return { kind: "reconnect" };
  const tags = readTags(tagText);
  const at = rest.indexOf(" :");
  const said = at < 0 ? "" : rest.slice(at + 2);
  if (command === "CLEARCHAT") return { kind: "clear", ...(said && { login: said }) };
  if (command === "CLEARMSG") return { kind: "clear", id: tags.get("target-msg-id") ?? "" };
  if (command !== "PRIVMSG" || !said) return undefined;
  const me = /^\x01ACTION (.*)\x01$/s.exec(said);
  const color = tags.get("color") ?? "";
  return {
    kind: "message",
    message: {
      id: tags.get("id") ?? "",
      login,
      name: tags.get("display-name") || login,
      color: /^#[0-9a-f]{6}$/i.test(color) ? color : "",
      pieces: cutEmotes(me?.[1] ?? said, tags.get("emotes") ?? ""),
      action: Boolean(me),
    },
  };
}

const address = "wss://irc-ws.chat.twitch.tv:443";
const kept = 60;
/** Busy chats have dozens of messages a second: they come in groups. */
const every = 250;

/** Follows one chat, whatever happens to the network, until closed. */
export function followChat(login: string, show: (messages: ChatMessage[], connected: boolean) => void): () => void {
  let messages: ChatMessage[] = [];
  let changed = false;
  let connected = false;
  let failures = 0;
  let over = false;
  let socket: WebSocket;
  let retry: ReturnType<typeof setTimeout> | undefined;

  const flush = setInterval(() => {
    if (changed) show(messages, connected);
    changed = false;
  }, every);

  function receive(event: ChatEvent): void {
    if (event.kind === "ping") socket.send(`PONG ${event.text}`);
    else if (event.kind === "reconnect") socket.close();
    else if (event.kind === "message") messages = [...messages, event.message].slice(-kept);
    else messages = messages.filter((message) => (event.id !== undefined ? message.id !== event.id : event.login !== undefined && message.login !== event.login));
    changed ||= event.kind === "message" || event.kind === "clear";
  }

  function connect(): void {
    socket = new WebSocket(address);
    socket.onopen = () => {
      failures = 0;
      connected = changed = true;
      socket.send("CAP REQ :twitch.tv/tags twitch.tv/commands");
      // The name that Twitch leaves to those who only read.
      socket.send(`NICK justinfan${Math.floor(10_000 + Math.random() * 80_000)}`);
      socket.send(`JOIN #${login}`);
    };
    socket.onmessage = ({ data }) => {
      for (const line of String(data).split("\r\n")) {
        const event = line && readLine(line);
        if (event) receive(event);
      }
    };
    socket.onclose = () => {
      if (over) return;
      connected = false;
      changed = true;
      retry = setTimeout(connect, Math.min(1000 * 2 ** failures++, 30_000));
    };
  }

  connect();
  return () => {
    over = true;
    clearInterval(flush);
    clearTimeout(retry);
    socket.close();
  };
}
