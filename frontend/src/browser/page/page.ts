import type { Direction } from "../../layouts";
import { feedSite, likeButton, shownVideo, step } from "./feed";
import { Marks } from "./marks";
import { centring, clip, rank, side, type Box } from "./geometry";
import { read, type Article } from "./read";

// Runs in the pages of the browser, in a world of its own: scripts of the page neither
// see it nor can call it. cmd/tivilauncher-browser calls its functions one at a time
// and does what they answer. Nothing goes the other way.

/** What a press led to, and what the program has to do. */
export type Answer =
  | { did: "moved" | "scrolled" | "none" }
  /** The page in the offered frame comes next. */
  | { did: "frame" }
  | { did: "click"; x: number; y: number }
  | { did: "type"; value: string; label: string; kind: "text" | "number" | "password"; submits: boolean }
  | { did: "list"; label: string; options: string[]; selected: number }
  /** Moves the mouse there, for the player to show its buttons. */
  | { did: "wake"; x: number; y: number }
  /** The program gives the keyboard to the page, without which the browser refuses the whole screen, then calls watch. */
  | { did: "play" }
  /** The video before or after shows, in a feed of them. */
  | { did: "feed" }
  /** The focus left the videos of a feed for what is around: back returns there. */
  | { did: "aside" }
  | { did: "video"; playing: boolean; time: number; length: number };

interface Candidate {
  element: Element;
  box: Box;
}

const roles = ["button", "link", "tab", "menuitem", "menuitemcheckbox", "menuitemradio", "checkbox", "radio", "switch", "option", "combobox", "textbox", "searchbox", "slider", "treeitem"];
const selector = [
  "a[href]", "button", "input", "select", "textarea", "summary", "video", "audio[controls]", "iframe", "area[href]", "[onclick]",
  "[tabindex]", "[contenteditable='']", "[contenteditable='true']",
  ...roles.map((role) => `[role=${role}]`),
].join(",");
const fields = /^(text|search|url|email|tel|password|number|date|time|month|week|datetime-local)$/;

/** Keeps the page readable on the way: one goes no further at once. */
const stride = 0.6;
const attempts = 24;
/** How much of the page a layer covers at least. A bar as wide as the page has to be higher: most pages have one. */
const layerSize = { box: 0.06, bar: 0.14 };
const seekStep = 10;
const controlsTime = 6000;

const marks = new Marks();
let current: Element | undefined;
let last: Box | undefined;
/** What the focus is on, in words: a page may draw it again as another element. */
let known = "";
let offered: HTMLIFrameElement | undefined;
let grabbed: HTMLInputElement | undefined;
let controlsUntil = 0;
/** The layer that keeps the focus, looked for at each press. */
let walls: Element | undefined;
const seen = new WeakSet<Element>();
/** Frames with nothing to use, and until when. */
const empty = new WeakMap<Element, number>();
let goal: { scroller: Element; top: number; until: number } | undefined;

const viewport = (): Box => ({ x: 0, y: 0, width: innerWidth, height: innerHeight });
const parentOf = (node: Node): Node | null =>
  (node as Element).assignedSlot ?? node.parentNode ?? (node instanceof ShadowRoot ? node.host : null);

function contains(outer: Node, inner: Node | null): boolean {
  for (let node = inner; node; node = node instanceof ShadowRoot ? node.host : parentOf(node)) if (node === outer) return true;
  return false;
}

function* ancestors(element: Element): Generator<Element> {
  for (let node = parentOf(element); node; node = parentOf(node)) {
    if (node instanceof ShadowRoot) node = node.host;
    if (node instanceof Element) yield node;
  }
}

function* roots(root: ParentNode): Generator<ParentNode> {
  yield root;
  for (const element of root.querySelectorAll("*")) if (element.shadowRoot) yield* roots(element.shadowRoot);
}

/** The label drawn in place of a box to tick. */
const drawn = (element: Element): Element =>
  element instanceof HTMLInputElement && (element.type === "checkbox" || element.type === "radio") && element.labels?.length
    ? element.labels[0]!
    : element;

function boxOf(element: Element): Box {
  const shown = drawn(element);
  const rects = shown.getClientRects();
  const whole = shown.getBoundingClientRect();
  let best: Box = whole;
  if (rects.length > 1) {
    // A link over several lines: its longest part, not the text around it.
    best = [...rects].reduce((a, b) => (b.width * b.height > a.width * a.height ? b : a));
  }
  // A link around a picture is only as high as a line.
  const child = element.localName === "a" ? element.firstElementChild?.getBoundingClientRect() : undefined;
  if (child && child.width * child.height > best.width * best.height * 1.5) best = child;
  return { x: best.x, y: best.y, width: best.width, height: best.height };
}

const typed = (element: Element): element is HTMLInputElement | HTMLTextAreaElement =>
  element instanceof HTMLTextAreaElement || (element instanceof HTMLInputElement && fields.test(element.type));
const editable = (element: Element): element is HTMLElement => typed(element) || (element instanceof HTMLElement && element.isContentEditable);

function usable(element: Element): boolean {
  if (element.matches(":disabled, [aria-disabled=true], [inert], [inert] *, [aria-hidden=true][tabindex='-1']")) return false;
  if (element instanceof HTMLInputElement) return element.type !== "hidden" && element.type !== "file";
  if (element instanceof HTMLIFrameElement) return (empty.get(element) ?? 0) < Date.now();
  if (element instanceof HTMLVideoElement) return true;
  if (element.hasAttribute("tabindex") && !element.matches("a[href], button, select, textarea, summary, [onclick]")) {
    if (element.getAttribute("role") && roles.includes(element.getAttribute("role")!)) return true;
    // Made to scroll, or around the things to use.
    return element.getAttribute("tabindex") !== "-1" && !element.querySelector("a[href], button, input, [role=button]");
  }
  return true;
}

function minimum(element: Element): [number, number] {
  if (element instanceof HTMLIFrameElement) return [80, 50];
  if (element instanceof HTMLVideoElement) return [200, 110];
  return [5, 5];
}

/** Where the things to use are looked for. */
function scope(): ParentNode {
  const dialogs = document.querySelectorAll("dialog:modal");
  return document.fullscreenElement ?? dialogs[dialogs.length - 1] ?? document;
}

/** What can be used in a part of the page, on the screen or off it. */
function candidates(area: Box, within: ParentNode = scope()): Candidate[] {
  const found: Candidate[] = [];
  for (const root of roots(within)) {
    for (const element of root.querySelectorAll(selector)) {
      const box = boxOf(element);
      const [width, height] = minimum(element);
      if (box.width < width || box.height < height) continue;
      if (box.x + box.width <= area.x || box.x >= area.x + area.width || box.y + box.height <= area.y || box.y >= area.y + area.height) continue;
      if (!usable(element)) continue;
      if (!drawn(element).checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue;
      found.push({ element, box });
    }
  }
  return found;
}

function hit(x: number, y: number): Element | null {
  let element = document.elementFromPoint(x, y);
  while (element?.shadowRoot) {
    const inner = element.shadowRoot.elementFromPoint(x, y);
    if (!inner || inner === element) break;
    element = inner;
  }
  return element;
}

const levels = 8;

/** Whether what covers a video is a part of its player, rather than something in front. */
function plays(video: Element, cover: Element): boolean {
  let level = 0;
  for (const outer of ancestors(video)) {
    if (level++ === levels || outer.matches("body, main, article")) return false;
    if (contains(outer, cover)) return !cover.closest("a, button");
  }
  return false;
}

/** The part of the page to show full screen with a video: its player, with its buttons. */
function player(video: Element): Element {
  const { width, height } = video.getBoundingClientRect();
  let best = video;
  for (const outer of ancestors(video)) {
    const box = outer.getBoundingClientRect();
    if (box.width > width * 1.15 || box.height > height * 1.25) break;
    best = outer;
  }
  return best;
}

/** A place where a click reaches an element, if any. */
function aim(element: Element): { x: number; y: number } | undefined {
  const box = clip(boxOf(element), viewport());
  if (box.width < 2 || box.height < 2) return undefined;
  for (const [across, down] of [[0.5, 0.5], [0.2, 0.5], [0.8, 0.5], [0.5, 0.2], [0.5, 0.8]] as const) {
    const x = box.x + box.width * across;
    const y = box.y + box.height * down;
    const found = hit(x, y);
    if (!found) continue;
    if (contains(element, found) || contains(drawn(element), found)) return { x, y };
    if (element instanceof HTMLVideoElement && plays(element, found)) return { x, y };
  }
  return undefined;
}

function scrolls(element: Element, axis: "x" | "y"): boolean {
  const room = axis === "y" ? element.scrollHeight - element.clientHeight : element.scrollWidth - element.clientWidth;
  if (room < 8) return false;
  if (element === document.scrollingElement) return true;
  const style = getComputedStyle(element);
  return /auto|scroll|overlay/.test(axis === "y" ? style.overflowY : style.overflowX);
}

function fixed(element: Element): Element | undefined {
  let found: Element | undefined;
  // Pages fix their whole text behind a dialog, for it not to scroll.
  for (const outer of [element, ...ancestors(element)]) if (!outer.matches("html, body") && getComputedStyle(outer).position === "fixed") found = outer;
  return found;
}

/** The bar that stays in place while the page scrolls, around an element. */
function bar(element: Element): Element | undefined {
  return [element, ...ancestors(element)].find((outer) => !outer.matches("html, body") && /fixed|sticky/.test(getComputedStyle(outer).position));
}

/** Whether an element can be shown, by scrolling if needed. */
function reachable({ element, box }: Candidate): boolean {
  if (walls && !contains(walls, element)) return false;
  if (aim(element)) return true;
  const area = viewport();
  const middle = { x: box.x + box.width / 2, y: box.y + box.height / 2 };
  for (const outer of ancestors(element)) {
    if (outer === document.body || outer === document.documentElement) break;
    const { overflowX, overflowY } = getComputedStyle(outer);
    if (overflowX === "visible" && overflowY === "visible") continue;
    const window = outer.getBoundingClientRect();
    if (middle.x < window.left || middle.x > window.right) return scrolls(outer, "x");
    if (middle.y < window.top || middle.y > window.bottom) return scrolls(outer, "y");
  }
  if (middle.x < 0 || middle.x > area.width) return false;
  if (middle.y < 0 || middle.y > area.height) return !fixed(element);
  // Something covers it: a bar goes when the page scrolls, a dialog does not.
  const cover = hit(middle.x, middle.y);
  if (!cover || fixed(element)) return false;
  for (const outer of [cover, ...ancestors(cover)]) {
    const { position } = getComputedStyle(outer);
    if (position !== "fixed" && position !== "sticky") continue;
    return outer.getBoundingClientRect().height < area.height * 0.4;
  }
  return false;
}

/** What is in front of the page: a dialog, a banner about cookies. */
function layer(): { element: Element; size: number } | undefined {
  const { width, height } = viewport();
  let best: { element: Element; size: number } | undefined;
  for (const [x, y] of [[0.5, 0.5], [0.15, 0.15], [0.85, 0.15], [0.5, 0.92], [0.1, 0.92], [0.9, 0.92], [0.9, 0.5]] as const) {
    const found = hit(width * x, height * y);
    const front = found && fixed(found);
    if (!front) continue;
    const box = clip(front.getBoundingClientRect(), viewport());
    const size = (box.width * box.height) / (width * height);
    const least = box.width < width * 0.9 ? layerSize.box : layerSize.bar;
    if (size >= least && size > (best?.size ?? 0)) best = { element: front, size };
  }
  return best;
}

/** Whether one has to answer a layer before going on with the page. */
function blocking({ element, size }: { element: Element; size: number }): boolean {
  if (size > 0.6) return true;
  const { left, top, right, bottom } = element.getBoundingClientRect();
  if (left > innerWidth / 2 || right < innerWidth / 2 || top > innerHeight / 2 || bottom < innerHeight / 2) return false;
  // In the middle, away from all the edges, or over a page that no longer scrolls.
  const apart = left > 8 && top > 8 && right < innerWidth - 8 && bottom < innerHeight - 8;
  return apart || [document.documentElement, document.body].some((outer) => /hidden|clip/.test(getComputedStyle(outer).overflowY));
}

function scrollBy(scroller: Element, top: number, repeat = false): void {
  // Presses add up while the page still moves.
  const from = goal?.scroller === scroller && goal.until > Date.now() ? goal.top : scroller.scrollTop;
  const to = Math.max(0, Math.min(scroller.scrollHeight - scroller.clientHeight, from + top));
  goal = { scroller, top: to, until: Date.now() + 300 };
  scroller.scrollTo({ top: to, behavior: repeat ? "instant" : "smooth" });
}

/** Scrolls what is around the focus, or the page. */
function scroll(direction: Direction, repeat: boolean): boolean {
  const vertical = direction === "up" || direction === "down";
  const sign = direction === "down" || direction === "right" ? 1 : -1;
  const page = document.scrollingElement ?? document.documentElement;
  const inner = current?.isConnected ? current : (hit(innerWidth / 2, innerHeight / 2) ?? page);
  for (const scroller of new Set([inner, ...ancestors(inner), page])) {
    if (scroller === document.body && scroller !== page) continue;
    if (!scrolls(scroller, vertical ? "y" : "x")) continue;
    const at = vertical ? scroller.scrollTop : scroller.scrollLeft;
    const end = vertical ? scroller.scrollHeight - scroller.clientHeight : scroller.scrollWidth - scroller.clientWidth;
    if (sign > 0 ? at >= end - 2 : at <= 1) continue;
    if (vertical) scrollBy(scroller, sign * Math.min(scroller.clientHeight, innerHeight) * stride, repeat);
    else scroller.scrollBy({ left: sign * scroller.clientWidth * stride, behavior: repeat ? "instant" : "smooth" });
    return true;
  }
  return false;
}

/** Brings an element where it reads well. False when it is too far to go at once. */
function show(element: Element, direction: Direction | undefined, repeat: boolean): boolean {
  for (const outer of ancestors(element)) {
    if (outer === document.scrollingElement || outer === document.body || outer === document.documentElement) break;
    const box = boxOf(element);
    const area = outer.getBoundingClientRect();
    if (scrolls(outer, "x") && (box.x < area.left + 24 || box.x + box.width > area.right - 24)) {
      outer.scrollBy({ left: box.x + box.width / 2 - area.left - area.width / 2, behavior: repeat ? "instant" : "smooth" });
    }
    if (scrolls(outer, "y") && (box.y < area.top + 24 || box.y + box.height > area.bottom - 24)) {
      scrollBy(outer, box.y + box.height / 2 - area.top - area.height / 2, repeat);
    }
  }
  const page = document.scrollingElement;
  if (!page || fixed(element) || document.fullscreenElement) return true;
  const box = boxOf(element);
  const aside = direction === "left" || direction === "right";
  if (aside && box.y >= 0 && box.y + box.height <= innerHeight) return true;
  const by = centring(box, innerHeight);
  const most = innerHeight * stride;
  const step = Math.max(-most, Math.min(most, by));
  if (step) scrollBy(page, step, repeat);
  return box.y - step < innerHeight * 0.92 && box.y + box.height - step > innerHeight * 0.08;
}

function focus(element: Element, direction?: Direction, repeat = false): Answer {
  if (element instanceof HTMLIFrameElement) {
    offered = element;
    return { did: "frame" };
  }
  grabbed = undefined;
  if (!show(element, direction, repeat)) return { did: "scrolled" };
  current = element;
  known = described(element);
  marks.ring(() => {
    if (!element.isConnected) return undefined;
    return (last = boxOf(element));
  });
  return { did: "moved" };
}

const nothing: Answer = { did: "none" };

const described = (element: Element): string =>
  [element.localName, element.getAttribute("role"), element.getAttribute("href"), element.getAttribute("aria-label"), element.textContent?.replace(/\s+/g, " ").trim().slice(0, 200)].join("|");

/** Finds what had the focus when the page has drawn it again at the same place. */
function renew(): void {
  if (!current || current.isConnected) return;
  current = undefined;
  if (!last) return;
  const { x, y } = last;
  const far = ({ box }: Candidate) => Math.hypot(box.x - x, box.y - y);
  const [same] = candidates(last)
    .filter((candidate) => far(candidate) < 40 && described(candidate.element) === known)
    .sort((a, b) => far(a) - far(b));
  if (same) focus(same.element, undefined, true);
}

/** Stops what still scrolls around an element: a click would fall next to it. */
function halt(element: Element): void {
  goal = undefined;
  for (const outer of new Set([...ancestors(element), document.scrollingElement ?? document.documentElement])) {
    if (scrolls(outer, "x") || scrolls(outer, "y")) outer.scrollTo({ left: outer.scrollLeft, top: outer.scrollTop, behavior: "instant" });
  }
}

/** What refuses the trackers in a banner: the buttons there are not all made as easy to find. */
const refusal = /sans accepter|tout refuser|je refuse|^refuser|reject all|decline|without accepting|only necessary/i;
const paying = /abonn|subscri/i;

function refusing(all: Candidate[]): Candidate | undefined {
  return all.find(({ element }) => {
    const text = (element as HTMLElement).innerText?.trim() ?? "";
    return text.length < 60 && refusal.test(text) && !paying.test(text);
  });
}

/** Where to start when nothing has the focus. */
function first(within?: ParentNode): Answer {
  const area = viewport();
  const all = candidates(area, within).filter((candidate) => aim(candidate.element));
  if (all.length === 0) return nothing;
  const no = within && refusing(all);
  if (no) return focus(no.element);
  const main = within ? undefined : all.filter(({ element }) => element.closest("main, article, [role=main]"));
  const order = main?.length ? main : all;
  const from = last && !within ? { x: last.x + last.width / 2, y: last.y + last.height / 2 } : { x: 0, y: 0 };
  const far = ({ box }: Candidate) => Math.hypot((box.x + box.width / 2 - from.x) * 0.5, box.y + box.height / 2 - from.y);
  return focus(order.reduce((a, b) => (far(b) < far(a) ? b : a)).element);
}

const address = (element: Element) => (element instanceof HTMLAnchorElement ? element.href : undefined);

function go(direction: Direction, repeat: boolean): Answer {
  const front = layer();
  walls = front && blocking(front) ? front.element : undefined;
  if (front && !seen.has(front.element)) {
    seen.add(front.element);
    if (!current || !contains(front.element, current)) {
      const answer = first(front.element);
      if (answer.did !== "none") return answer;
    }
  }
  const area = viewport();
  renew();
  // A dialog has opened over it.
  if (current && walls && !contains(walls, current) && !aim(current)) current = undefined;
  if (!current) {
    const answer = first();
    return answer.did === "none" && scroll(direction, repeat) ? { did: "scrolled" } : answer;
  }
  const box = boxOf(current);
  const more = innerHeight * (stride + 0.2);
  const wide: Box = {
    x: -innerWidth,
    width: innerWidth * 3,
    y: direction === "up" ? -more : 0,
    height: innerHeight + (direction === "up" || direction === "down" ? more : 0),
  };
  const here = address(current);
  const home = bar(current);
  const vertical = direction === "up" || direction === "down";
  const later: Candidate[] = [];
  let tries = attempts;
  for (const candidate of rank(clip(box, area), candidates(wide), direction)) {
    const { element } = candidate;
    if (element === current || (element.localName !== "iframe" && contains(element, current))) continue;
    // The picture and the title of one article are one stop.
    if (here && address(element) === here && near(box, candidate.box)) continue;
    if (tries-- === 0) break;
    if (!reachable(candidate)) continue;
    // Bars are always near: one gets to them at the end of the page only.
    const pinned = vertical && bar(element);
    if (pinned && pinned !== home) later.push(candidate);
    else return focus(element, direction, repeat);
  }
  if (scroll(direction, repeat)) return { did: "scrolled" };
  return later[0] ? focus(later[0].element, direction, repeat) : nothing;
}

/** The focus is on what surrounds the videos of a feed. */
let aside = false;
/** Sites start without sound. The remote is there for it, unless the user chose silence on the page. */
let sound = true;

/** The feed of videos that shows, when nothing is in front of it. */
function feed(): { site: NonNullable<ReturnType<typeof feedSite>>; video?: HTMLVideoElement; box: Box } | undefined {
  const site = document.fullscreenElement ? undefined : feedSite(location);
  if (!site) {
    aside = false;
    return undefined;
  }
  const video = shownVideo();
  const box: Box = video?.getBoundingClientRect() ?? { x: innerWidth * 0.3, y: innerHeight * 0.1, width: innerWidth * 0.4, height: innerHeight * 0.8 };
  // Some dialogs are not fixed, and only say what they are.
  const dialog = hit(box.x + box.width / 2, box.y + box.height / 2)?.closest("[role=dialog], [aria-modal=true]");
  if (dialog && !(video && contains(dialog, video))) return undefined;
  const front = layer();
  if (front && !(video && contains(front.element, video))) {
    const over = front.element.getBoundingClientRect();
    const across = Math.min(over.right, box.x + box.width) - Math.max(over.left, box.x);
    const down = Math.min(over.bottom, box.y + box.height) - Math.max(over.top, box.y);
    if (blocking(front) || (across > 0 && down > 0 && across * down > box.width * box.height * 0.1)) return undefined;
  }
  return video ? { site, video, box } : { site, box };
}

const unmute = (video: HTMLVideoElement): void => void (sound && video.muted && (video.muted = false));
if (feedSite(location)) {
  // Not "play": it comes while the page still moves, before the video shows.
  document.addEventListener("timeupdate", ({ target }) => target === shownVideo() && unmute(target as HTMLVideoElement), true);
  document.addEventListener("volumechange", ({ target }) => aside && target === shownVideo() && (sound = !(target as HTMLVideoElement).muted), true);
}

/** The keys while the videos of a feed show. Undefined when they mean the usual. */
function browse(key: Direction | "ok"): Answer | undefined {
  const shown = feed();
  if (!shown || aside) return undefined;
  const { site, video, box } = shown;
  if (key === "left" || key === "right") {
    const like = key === "right" ? likeButton(site) : undefined;
    const target = like ?? rank(box, candidates(viewport()), key).find((candidate) => aim(candidate.element))?.element;
    if (!target || target instanceof HTMLIFrameElement) return nothing;
    aside = true;
    focus(target, key);
    return { did: "aside" };
  }
  marks.hide();
  current = undefined;
  if (video) unmute(video);
  if (key === "ok") {
    if (!video) return nothing;
    if (video.paused) play(video);
    else video.pause();
    return told(video);
  }
  step(site, key === "down" ? 1 : -1);
  return { did: "feed" };
}

const near = (a: Box, b: Box) =>
  a.x < b.x + b.width + 40 && b.x < a.x + a.width + 40 && a.y < b.y + b.height + 40 && b.y < a.y + a.height + 40;

function largest(within: ParentNode): HTMLVideoElement | undefined {
  let best: HTMLVideoElement | undefined;
  let size = 0;
  for (const root of roots(within)) {
    for (const video of root.querySelectorAll("video")) {
      const { width, height } = video.getBoundingClientRect();
      if (width * height > size) [best, size] = [video, width * height];
    }
  }
  return best;
}

const told = (video: HTMLVideoElement): Answer => ({
  did: "video",
  playing: !video.paused,
  time: video.currentTime,
  length: Number.isFinite(video.duration) ? video.duration : 0,
});

function play(video: HTMLVideoElement): void {
  void video.play().catch(() => undefined);
}

/** The keys while something fills the screen. Undefined when they mean the usual. */
function watch(key: Direction | "ok", repeat: boolean): Answer | undefined {
  const full = document.fullscreenElement;
  if (!full) return undefined;
  if (full instanceof HTMLIFrameElement) {
    offered = full;
    return { did: "frame" };
  }
  const video = full instanceof HTMLVideoElement ? full : largest(full);
  if (!video) return undefined;
  if (Date.now() < controlsUntil && !(full instanceof HTMLVideoElement)) {
    controlsUntil = Date.now() + controlsTime;
    return undefined;
  }
  marks.hide();
  current = undefined;
  if (key === "ok") {
    if (video.paused) play(video);
    else video.pause();
    return told(video);
  }
  if (key === "left" || key === "right") {
    const range = video.seekable;
    const to = video.currentTime + (key === "right" ? 1 : -1) * seekStep * (repeat ? 2 : 1);
    if (range.length) video.currentTime = Math.max(range.start(0), Math.min(range.end(range.length - 1) - 0.5, to));
    return told(video);
  }
  controlsUntil = Date.now() + controlsTime;
  return { did: "wake", x: innerWidth / 2, y: innerHeight * 0.85 };
}

function label(element: Element): string {
  const input = element as HTMLInputElement;
  const text =
    element.getAttribute("aria-label") || input.labels?.[0]?.innerText || input.placeholder || element.getAttribute("title") || "";
  return text.replace(/\s+/g, " ").trim().slice(0, 80);
}

function submits(element: Element): boolean {
  if (!(element instanceof HTMLInputElement)) return false;
  if (element.type === "search" || /^(search|go)$/.test(element.enterKeyHint) || element.getAttribute("role") === "searchbox") return true;
  const { form } = element;
  return Boolean(form) && [...form!.elements].filter((other) => typed(other) && other.checkVisibility()).length === 1;
}

function ask(element: HTMLElement): Answer {
  const secret = element instanceof HTMLInputElement && element.type === "password";
  const text = typed(element) ? element.value : element.innerText;
  const kind = secret ? "password" : element instanceof HTMLInputElement && /^(number|tel|date|time)$/.test(element.type) ? "number" : "text";
  return { did: "type", value: secret ? "" : text.slice(0, 2000), label: label(element), kind, submits: submits(element) };
}

/** Uses an element. The program does what the page alone cannot. */
function use(element: Element, at?: { x: number; y: number }): Answer {
  if (element instanceof HTMLIFrameElement) {
    offered = element;
    return { did: "frame" };
  }
  if (element instanceof HTMLSelectElement) {
    return { did: "list", label: label(element), options: [...element.options].slice(0, 400).map(({ text }) => text.slice(0, 120)), selected: element.selectedIndex };
  }
  if (editable(element) && !(element as HTMLInputElement).readOnly) return ask(element);
  if (element instanceof HTMLInputElement && element.type === "range" && !at) {
    grabbed = grabbed === element ? undefined : element;
    marks.grab(Boolean(grabbed));
    return { did: "moved" };
  }
  if (element instanceof HTMLVideoElement && !at && element.readyState > 0) return { did: "play" };
  const place = at ?? aim(element);
  if (place) return { did: "click", ...place };
  if (element instanceof HTMLElement) element.click();
  return { did: "moved" };
}

function change(element: Element): void {
  element.dispatchEvent(new Event("input", { bubbles: true }));
  element.dispatchEvent(new Event("change", { bubbles: true }));
}

/** What the fields of a browser want, from what one writes. */
function written(element: Element, value: string): string {
  if (!(element instanceof HTMLInputElement) || element.type !== "date") return value;
  const [, day, month, year] = /^(\d{1,2})\D(\d{1,2})\D(\d{4})$/.exec(value) ?? [];
  return year ? `${year}-${month!.padStart(2, "0")}-${day!.padStart(2, "0")}` : value;
}

/** What was paused for the page to rest. */
const rested = new Set<HTMLMediaElement>();

const tv = {
  /** Something else shows: nothing plays meanwhile, and what did goes on afterwards. */
  rest(on: boolean): void {
    if (on) {
      for (const root of roots(document)) {
        for (const media of root.querySelectorAll<HTMLMediaElement>("video, audio")) {
          if (media.paused) continue;
          media.pause();
          rested.add(media);
        }
      }
      return;
    }
    for (const media of rested) if (media.isConnected) void media.play().catch(() => {});
    rested.clear();
  },

  press(direction: Direction, repeat = false): Answer {
    const watched = watch(direction, repeat) ?? browse(direction);
    if (watched) return watched;
    if (grabbed?.isConnected && (direction === "left" || direction === "right")) {
      if (direction === "right") grabbed.stepUp();
      else grabbed.stepDown();
      change(grabbed);
      return { did: "moved" };
    }
    return go(direction, repeat);
  },

  ok(): Answer {
    const watched = watch("ok", false) ?? browse("ok");
    if (watched) return watched;
    renew();
    if (!current) return first();
    halt(current);
    show(current, undefined, true);
    return use(current);
  },

  /** From what surrounds the videos of a feed to the videos. "none" when back means the usual. */
  back(): Answer {
    if (!feed() || !aside) return nothing;
    aside = false;
    tv.leave();
    return { did: "moved" };
  },

  /** Comes in from the page around, which may be scrolled to it only in part. */
  enter(direction: Direction): Answer {
    if (document.fullscreenElement) return { did: "moved" };
    const all = candidates(viewport()).filter(({ element }) => aim(element));
    const found = refusing(all) ?? rank(side(viewport(), direction), all, direction)[0];
    if (found) return focus(found.element, direction);
    return scroll(direction, false) ? { did: "scrolled" } : nothing;
  },
  /** The program is in the frame offered. */
  entered(): void {
    if (!offered) return;
    show(offered, undefined, false);
    current = offered;
    marks.hide();
  },
  /** There is nothing to use in the frame offered. */
  skip(): void {
    if (offered) empty.set(offered, Date.now() + 10_000);
  },
  /** The focus goes to the page around. */
  leave(): void {
    current = undefined;
    marks.hide();
  },
  frame: () => offered,
  /** Where the page of the frame offered starts. */
  corner() {
    const box = offered?.getBoundingClientRect();
    return box ? { x: box.x + offered!.clientLeft, y: box.y + offered!.clientTop } : { x: 0, y: 0 };
  },

  /** What a real keyboard would write in, if anything. */
  field: (): Answer => (current?.isConnected && editable(current) ? ask(current) : nothing),
  /** The field that a click of ours has opened, as a magnifying glass does. */
  opened(): Answer {
    let active = document.activeElement;
    while (active?.shadowRoot?.activeElement) active = active.shadowRoot.activeElement;
    if (!active || active === current || !editable(active) || !aim(active)) return nothing;
    focus(active);
    return ask(active);
  },
  fill(value: string): void {
    if (!(current instanceof HTMLElement)) return;
    const text = written(current, value);
    current.focus({ preventScroll: true });
    if (current instanceof HTMLInputElement && !/^(text|search|url|tel|password|email)$/.test(current.type)) {
      current.value = text;
      return change(current);
    }
    // As if it was typed: some pages only believe that.
    if (typed(current)) current.select();
    else getSelection()?.selectAllChildren(current);
    document.execCommand(text ? "insertText" : "delete", false, text);
    if (typed(current)) current.dispatchEvent(new Event("change", { bubbles: true }));
  },
  choose(index: number): void {
    if (!(current instanceof HTMLSelectElement)) return;
    if (current.multiple) current.options[index]!.selected = !current.options[index]!.selected;
    else current.selectedIndex = index;
    change(current);
  },

  /** A click of the pointer. */
  at(x: number, y: number): Answer {
    const found = hit(x, y);
    if (!found) return nothing;
    const target = [found, ...ancestors(found)].find((element) => element.matches("iframe, select, input, textarea, a, button") || editable(element));
    current = target ?? found;
    return target ? use(target, { x, y }) : { did: "click", x, y };
  },
  point: (direction: Direction, held: boolean) => marks.push(direction, held),
  pointer: (shown: boolean) => {
    if (shown) tv.leave();
    return marks.pointer(shown);
  },
  where: () => marks.where(),

  /** Plays the video that has the focus on the whole screen. */
  watch(): void {
    if (!(current instanceof HTMLVideoElement)) return;
    const video = current;
    if (video.paused) play(video);
    // The page around may forbid it to a frame: the video plays all the same.
    void player(video).requestFullscreen().catch(() => video.requestFullscreen().catch(() => undefined));
  },
  leaveFullScreen: () => void document.exitFullscreen().catch(() => undefined),
  read: (): Article | undefined => read(),
};

export type Tv = typeof tv;
Object.assign(globalThis, { tv });
