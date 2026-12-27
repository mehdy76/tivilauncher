import { expect, test } from "vitest";
import { messagesFor } from "../i18n";
import type { Order, PageState, Scene } from "./link";
import { clock, menuItems, Session } from "./session.svelte";
import { wordsFor } from "./words";

const bar = { number: 0, host: "", secure: true, loading: false };
const page: PageState = {
  title: "Arte", host: "arte.tv", address: "https://arte.tv/", back: true, forward: false, kept: false, pinned: false, zoom: 100, pointer: false, blocking: true, blocker: true,
};

function start(scene: Partial<Scene>) {
  const orders: Order[] = [];
  const session = new Session(wordsFor("fr-FR"), messagesFor("fr"), "azerty", (order) => orders.push(order));
  session.change({ show: "", bar, ...scene });
  const press = (...keys: string[]) => keys.forEach((key) => session.press({ key, repeat: false }));
  return { orders, session, press };
}

test("the menu follows the page", () => {
  const actions = menuItems(page, wordsFor("fr")).map(({ action }) => action);
  expect(actions).toContain("back");
  expect(actions).not.toContain("forward");
  expect(menuItems({ ...page, kept: true, pinned: true }, wordsFor("fr")).map(({ action }) => action)).toEqual(expect.arrayContaining(["forget", "unpin"]));
});

test("zooming keeps the menu where it is", () => {
  const { orders, session, press } = start({ show: "menu", page });
  while (session.items[session.focused]!.action !== "zoom") press("ArrowDown");
  press("ArrowRight");
  expect(orders).toEqual([{ do: "zoom", index: 1 }]);
  session.change({ show: "menu", page: { ...page, back: false, zoom: 110 }, bar });
  expect(session.items[session.focused]).toMatchObject({ action: "zoom", value: "110 %" });
  press("ArrowDown", "Enter");
  expect(orders.at(-1)).toEqual({ do: "allow" });
});

test("a switch that is off everywhere does nothing here", () => {
  const { orders, session, press } = start({ show: "menu", page: { ...page, blocker: false, blocking: false } });
  while (session.items[session.focused]!.action !== "ads") press("ArrowDown");
  press("Enter");
  expect(orders).toEqual([]);
});

test("an address is typed with the remote or a keyboard, while the page loads", () => {
  const { orders, session, press } = start({ show: "keyboard", purpose: "address" });
  press("Enter", "+r", "+t");
  session.change({ show: "keyboard", purpose: "address", bar: { ...bar, number: 3 } });
  press("+e", "+x", "Backspace", "Enter");
  expect(orders).toEqual([{ do: "go", value: "arte" }]);
});

test("the buttons of a controller", () => {
  const { orders, session, press } = start({ show: "keyboard", purpose: "search", value: "Lyon" });
  press("Erase", "NextTab", "PreviousTab", "PageDown", "Enter");
  expect(orders).toEqual([{ do: "fill", value: "Lyo " }]);
  expect(session.entry?.upper).toBe(true);
  const list = start({ show: "list", purpose: "select", options: Array.from("abcdefgh"), selected: 1 });
  list.press("PageDown", "ScrollDown", "PageUp");
  expect(list.session.focused).toBe(2);
});

test("a certificate that proves nothing leaves no way in", () => {
  const { session } = start({ show: "error", kind: "certificate", label: "a.fr" });
  expect(session.buttons.map(({ order }) => order)).toEqual(["close"]);
  expect(start({ show: "error", kind: "offline" }).session.buttons.map(({ order }) => order)).toEqual(["retry", "close"]);
});

test("lists and questions", () => {
  const list = start({ show: "list", purpose: "select", options: ["a", "b", "c"], selected: 1 });
  list.press("ArrowDown", "ArrowDown", "Enter");
  expect(list.orders).toEqual([{ do: "choose", index: 2 }]);
  const question = start({ show: "dialog", kind: "confirm", label: "?" });
  question.press("ArrowRight", "Enter");
  expect(question.orders).toEqual([{ do: "close" }]);
  const prompt = start({ show: "dialog", kind: "prompt", label: "?", value: "x" });
  prompt.press("+y", "Enter");
  expect(prompt.orders).toEqual([{ do: "accept", value: "xy" }]);
});

test("the time of a video", () => {
  expect([clock(5), clock(754), clock(3661)]).toEqual(["0:05", "12:34", "1:01:01"]);
});
