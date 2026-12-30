import { offers } from "./quality";
import { simulatePad } from "../input/dev";
import type { ChatMessage, followChat } from "./irc";
import type { Link, Part, Word } from "./link";
import type { Order, Status } from "./session.svelte";
import { simulatedFollowing } from "../screens/twitch/dev";

// Development only: /player.html?channel=domingo&chat=true (or video=1) shows the page
// above pictures that stand for the streams. &ad=6 is how long the advertisements last,
// in seconds, and &break=5 when another one comes in the middle. "voisin" and "discret" are not followed: a very long title, and no
// category. &confirm for a button of Twitch that only the mouse can press. &pad for a controller: see ../input/dev.ts. F9 does what the launcher does to play "ponce" instead, F8 next to it.
const query = new URLSearchParams(location.search);
const adTime = Number(query.get("ad") ?? 6) * 1000;
const breakAt = Number(query.get("break") ?? 0) * 1000;
const video = query.has("video");

const ground = document.createElement("div");
ground.style.cssText = "position:absolute;inset:0;background:black";
document.body.prepend(ground);

/** What F8 adds, one after the other. */
const more = ["ponce", "kamet0", "zerator"];

let hear: (word: Word) => void = () => {};
const shown = new Map<number, { element: HTMLElement; status: Status; position: number }>();

function become(id: number, status: Status): void {
  const stream = shown.get(id);
  if (!stream) return;
  stream.status = status;
  stream.element.dataset["status"] = status;
  stream.element.querySelector("i")!.textContent = status;
  stream.element.style.filter = status === "playing" ? "" : "saturate(0.3)";
  hear({ from: "stream", id, status });
}

const simulatedQualities = offers([["chunked", 1080, 60], ["720p60", 720, 60], ["480p30", 480, 30], ["160p30", 160, 30]].map(([group, height, framerate]) => ({ name: "", group, height, framerate })));

function open({ id, value }: Part): void {
  const element = document.createElement("div");
  const image = simulatedFollowing.find(({ login }) => login === value)?.thumbnail ?? simulatedFollowing[id % 5]!.thumbnail;
  element.style.cssText = `position:absolute;background:center/cover url('${image}');color:white;font:600 24px sans-serif;box-sizing:border-box;padding:12px`;
  element.innerHTML = `<b></b> <i></i>`;
  element.querySelector("b")!.textContent = value;
  element.dataset["login"] = value;
  ground.append(element);
  shown.set(id, { element, status: "opening", position: 600 });
  setTimeout(() => become(id, "loading"), 200);
  if (query.has("confirm")) {
    const button = document.createElement("div");
    button.className = "confirm";
    button.textContent = "Commencer";
    button.style.cssText = "position:absolute;left:40%;top:45%;width:20%;height:10%;background:purple;text-align:center";
    element.append(button);
    setTimeout(() => (become(id, "blocked"), hear({ from: "stream", id, asking: true })), 700);
    return;
  }
  setTimeout(() => hear({ from: "stream", id, qualities: simulatedQualities }), 900);
  setTimeout(() => become(id, value === "etoiles" ? "ended" : video ? "playing" : "ad"), 700);
  setTimeout(() => shown.get(id)?.status === "ad" && become(id, "playing"), 700 + adTime);
  if (breakAt > 0) {
    setTimeout(() => become(id, "ad"), 700 + adTime + breakAt);
    setTimeout(() => shown.get(id)?.status === "ad" && become(id, "playing"), 700 + adTime + breakAt + 30_000);
  }
}

setInterval(() => {
  for (const [id, stream] of shown) {
    if (!video) continue;
    if (stream.status === "playing") stream.position++;
    hear({ from: "stream", id, position: stream.position, duration: 7200 });
  }
}, 1000);

/** Channels that are not followed, to look at: told about only while they play. */
const strangers = [
  { login: "voisin", name: "LeVoisinDuDessus", game: "Just Chatting", viewers: 48_213, title: "GRAND TOURNOI ENTRE VOISINS !! on joue toute la nuit avec les abonnés, le perdant fait la vaisselle de tout l’immeuble pendant un mois | !planning !discord !merch" },
  { login: "discret", name: "Discret", game: "", viewers: 1, title: "Petite soirée tranquille" },
].map((stranger) => ({ ...stranger, thumbnail: "" }));

export const simulated: Link = {
  arrange: (parts) => {
    for (const [id, { element }] of shown) {
      if (parts.some((part) => part.id === id)) continue;
      element.remove();
      shown.delete(id);
    }
    parts.forEach((part, i) => {
      if (!shown.has(part.id)) open(part);
      const { style } = shown.get(part.id)!.element;
      Object.assign(style, { left: `${part.x * 100}%`, top: `${part.y * 100}%`, width: `${part.width * 100}%`, height: `${part.height * 100}%`, zIndex: part.behind ? 0 : i + 1 });
    });
  },
  tell: (id, command) => {
    if (command.do === "pause") become(id, "paused");
    else if (command.do === "play") become(id, "playing");
    else if (command.do === "retry") become(id, "playing");
    else if (command.do === "seek") shown.get(id)!.position = command.to;
    console.info("stream", id, JSON.stringify(command));
  },
  click: (id, x, y) => {
    console.info("click", id, x.toFixed(3), y.toFixed(3));
    const button = shown.get(id)?.element.querySelector(".confirm");
    if (!button || Math.abs(x - 0.5) > 0.1 || Math.abs(y - 0.5) > 0.05) return;
    button.remove();
    hear({ from: "stream", id, asking: false });
    become(id, "playing");
  },
  save: (settings) => console.info("save", JSON.stringify(settings)),
  close: () => console.info("close"),
  leave: async () => false,
  add: async () => {
    console.info("add");
    return !query.has("alone");
  },
  state: async () => ({
    settings: undefined,
    lives: query.has("alone") ? [] : simulatedFollowing,
    others: strangers.filter(({ login }) => [...shown.values()].some(({ element }) => element.dataset["login"] === login)),
  }),
  onWord: (listener) => {
    hear = listener;
    simulatePad(({ up, key, repeat }) => !up && hear({ from: "host", key, repeat, pad: true }), { F10: "Menu" });
  },
  onOrder: (listener) => {
    let added = 0;
    window.addEventListener("keydown", ({ key }) => {
      const order: Order = { kind: "channel", value: key === "F8" ? more[added++ % more.length]! : "ponce", beside: key === "F8" };
      if (key === "F8" || key === "F9") listener(order);
    });
  },
};

const lines = ["Bonsoir tout le monde !", "GG", "Quel jeu ce soir ?", "Il a vraiment fait ça mdrrr je n’y crois pas du tout", "+1", "La musique est trop bien, c’est quoi le titre ?"];
const authors = [["Marmotte_42", "#1E90FF"], ["Zoé", ""], ["un_nom_de_spectateur_long", "#000080"], ["kiwi", "#00FF7F"]] as const;

export const simulatedChat: typeof followChat = (_, show) => {
  let messages: ChatMessage[] = [];
  let count = 0;
  const timer = setInterval(() => {
    const [name, color] = authors[count % authors.length]!;
    messages = [...messages, { id: String(count), login: name, name, color, pieces: [{ text: lines[count++ % lines.length]! }], action: false }].slice(-60);
    show(messages, true);
  }, 500);
  return () => clearInterval(timer);
};
