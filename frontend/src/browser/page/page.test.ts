// @ts-nocheck: the types of Node are not among the dependencies.
import { spawn, type ChildProcess } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { build } from "vite";
import { afterAll, beforeAll, beforeEach, expect, test } from "vitest";
import type { Direction } from "../../layouts";

// Where things are on a page is only known by a real browser: this runs the script in
// Edge, without a window, on the pages of the folder "fixtures".

const edge = ["ProgramFiles(x86)", "ProgramFiles"]
  .map((name) => join(process.env[name] ?? "", "Microsoft/Edge/Application/msedge.exe"))
  .find((path) => existsSync(path));
const fixtures = join(import.meta.dirname, "fixtures");

let folder: string;
let browser: ChildProcess;
let socket: WebSocket;
let script: string;
let next = 1;
let paused: ((event: { requestId: string; request: { url: string } }) => void) | undefined;
const waiting = new Map<number, (message: { result?: any; error?: { message: string } }) => void>();

function call(method: string, params: object = {}): Promise<any> {
  const id = next++;
  socket.send(JSON.stringify({ id, method, params }));
  return new Promise((resolve, reject) =>
    waiting.set(id, ({ result, error }) => (error ? reject(new Error(`${method}: ${error.message}`)) : resolve(result))),
  );
}

async function run(expression: string): Promise<any> {
  const { result, exceptionDetails } = await call("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true, userGesture: true });
  if (exceptionDetails) throw new Error(exceptionDetails.exception?.description ?? exceptionDetails.text);
  return result.value;
}

const pause = (time: number) => new Promise((resolve) => setTimeout(resolve, time));

async function until<T>(read: () => Promise<T | undefined> | T | undefined): Promise<T> {
  for (let i = 0; i < 200; i++) {
    const value = await read();
    if (value) return value;
    await pause(50);
  }
  throw new Error("nothing came");
}

async function open(name: string): Promise<void> {
  const html = await readFile(join(fixtures, name), "utf8");
  const frame = await readFile(join(fixtures, "frame.html"), "utf8");
  await call("Page.navigate", { url: "about:blank" });
  const { frameTree } = await call("Page.getFrameTree");
  await call("Page.setDocumentContent", {
    frameId: frameTree.frame.id,
    html: html.replace('src="frame.html"', `srcdoc="${frame.replaceAll('"', "&quot;")}"`),
  });
  await until(() => run("document.readyState === 'complete'"));
  await run(script);
  // What has the focus is where the ring is, which a page cannot know: the test asks.
  await run(`globalThis.focused = () => { const a = tv.ok(); return a.did === "click" ? document.elementFromPoint(a.x, a.y).id : a.did }`);
}

/** Opens a page of this folder under an address of the web, without asking it. */
async function pose(name: string, url: string): Promise<void> {
  const body = Buffer.from(await readFile(join(fixtures, name))).toString("base64");
  await call("Fetch.enable", { patterns: [{ urlPattern: "*" }] });
  paused = ({ requestId, request }) =>
    void call("Fetch.fulfillRequest", { requestId, responseCode: request.url === url ? 200 : 404, responseHeaders: [{ name: "Content-Type", value: "text/html" }], body: request.url === url ? body : "" })
      .catch(() => {}); // a late one, such as the icon, once the page is there
  await call("Page.navigate", { url });
  await until(() => run(`location.href === ${JSON.stringify(url)} && document.readyState === 'complete'`).catch(() => undefined));
  await call("Fetch.disable");
  await run(script);
  await run(`globalThis.focused = () => { const a = tv.ok(); return a.did === "click" ? document.elementFromPoint(a.x, a.y).closest("[id]").id : a.did }`);
}

const press = async (...directions: Direction[]) => {
  let answer;
  for (const direction of directions) {
    answer = await run(`tv.press("${direction}")`);
    await pause(350); // the page scrolls
  }
  return answer.did as string;
};

/** Goes down until something has the focus. */
async function reach(id: string, direction: Direction = "down", most = 40): Promise<number> {
  for (let i = 1; i <= most; i++) {
    const did = await press(direction);
    if (did === "moved" && (await run("focused()")) === id) return i;
    if (did === "none" || did === "frame") break;
  }
  throw new Error(`${id} was not reached`);
}

beforeAll(async () => {
  if (!edge) return;
  const built = await build({
    configFile: false,
    logLevel: "silent",
    build: { write: false, minify: false, lib: { entry: join(import.meta.dirname, "page.ts"), formats: ["iife"], name: "page" } },
  });
  const output = Array.isArray(built) ? built[0] : built;
  if (!output || !("output" in output)) throw new Error("not built");
  script = output.output[0].code;
  folder = await mkdtemp(join(tmpdir(), "tivilauncher-page-"));
  browser = spawn(edge, ["--headless=new", "--remote-debugging-port=0", `--user-data-dir=${folder}`, "--mute-audio", "--no-first-run", "--window-size=1280,800", "about:blank"], { stdio: "ignore" });
  const port = await until(() => {
    const path = join(folder, "DevToolsActivePort");
    return existsSync(path) ? readFileSync(path, "utf8").split("\n")[0] : undefined;
  });
  const page = await until(async () => {
    const targets = (await (await fetch(`http://127.0.0.1:${port}/json`)).json()) as { type: string; webSocketDebuggerUrl: string }[];
    return targets.find(({ type }) => type === "page");
  });
  socket = new WebSocket(page.webSocketDebuggerUrl);
  socket.onmessage = ({ data }) => {
    const message = JSON.parse(data as string);
    if (message.method === "Fetch.requestPaused") paused?.(message.params);
    waiting.get(message.id)?.(message);
    waiting.delete(message.id);
  };
  await new Promise((resolve) => (socket.onopen = resolve));
}, 60_000);

afterAll(async () => {
  if (!edge) return;
  const ended = new Promise((resolve) => browser.once("exit", resolve));
  await call("Browser.close").catch(() => browser.kill());
  await ended;
  await rm(folder, { recursive: true, force: true, maxRetries: 20, retryDelay: 200 }).catch(() => undefined);
});

beforeEach(() => (edge ? open("article.html") : undefined));

test.skipIf(!edge)("the first press shows the focus in the article, then it goes around", { timeout: 60_000 }, async () => {
  expect(await press("down")).toBe("moved");
  expect(await run("focused()")).toBe("first");
  await press("up");
  expect(await run("focused()")).toBe("home");
  await press("right", "right");
  expect(await run("focused()")).toBe("search");
  expect(await press("right")).toBe("none");
  await press("left");
  expect(await run("focused()")).toBe("news");
});

test.skipIf(!edge)("a long text scrolls by less than a screen at once", { timeout: 60_000 }, async () => {
  await press("down");
  let before = 0;
  for (;;) {
    const did = await press("down");
    const now = await run("scrollY");
    expect(now - before).toBeLessThan(800 * 0.7);
    before = now;
    if (did === "moved" && (await run("focused()")) === "deep") break;
    expect(did).toBe("scrolled");
  }
  // Not behind the bar at the top.
  expect(await run("document.getElementById('deep').getBoundingClientRect().top")).toBeGreaterThan(70);
  // And back up.
  await reach("first", "up");
});

test.skipIf(!edge)("a row scrolls to what it hides", { timeout: 60_000 }, async () => {
  await reach("r1");
  await press("right", "right", "right");
  expect(await run("focused()")).toBe("r4");
  expect(await press("right")).toBe("none");
});

/** OK as the program does it, and what the click reached. */
async function clicked(): Promise<string> {
  await run("globalThis.reached = ''; document.addEventListener('click', (e) => { e.preventDefault(); reached = e.target.closest('[id]')?.id ?? ''; }, { capture: true, once: true })");
  const { did, x, y } = await run("tv.ok()");
  if (did !== "click") return did;
  await pause(40); // the keyboard is lent, then the mouse moves
  for (const type of ["mousePressed", "mouseReleased"]) await call("Input.dispatchMouseEvent", { type, x, y, button: "left", clickCount: 1 });
  return run("reached");
}

test.skipIf(!edge)("OK uses what the page has drawn again in the same place", { timeout: 60_000 }, async () => {
  await reach("r1");
  await run("{ const old = document.getElementById('r1'); old.replaceWith(old.cloneNode(true)); }");
  expect(await clicked()).toBe("r1");
  // Something else in its place is only shown.
  await run("{ const old = document.getElementById('r1'); const other = old.cloneNode(true); other.textContent = 'Supprimer'; if (other.href) other.href = '/autre'; old.replaceWith(other); }");
  expect(await run("tv.ok().did")).toBe("moved");
});

test.skipIf(!edge)("fields, lists, boxes to tick, shadows and frames", { timeout: 60_000 }, async () => {
  await reach("r1");
  await press("down");
  expect(await run("tv.ok()")).toEqual({ did: "type", value: "", label: "Ville", kind: "text", submits: false });
  await run("globalThis.heard = []; for (const e of ['input', 'change']) document.addEventListener(e, () => heard.push(e))");
  await run("tv.fill('Lyon')");
  expect(await run("document.getElementById('city').value")).toBe("Lyon");
  expect(await run("heard")).toEqual(["input", "change"]);
  await run("tv.fill('')");
  expect(await run("document.getElementById('city').value")).toBe("");
  await press("down");
  expect(await run("tv.ok()")).toMatchObject({ did: "list", options: ["Un", "Deux", "Trois"], selected: 0 });
  await run("tv.choose(2)");
  expect(await run("document.getElementById('pick').value")).toBe("Trois");
  await press("down");
  expect(await run("tv.ok().did")).toBe("click");
  await press("down");
  const { x, y } = await run("tv.ok()");
  for (const type of ["mousePressed", "mouseReleased"]) await call("Input.dispatchMouseEvent", { type, x, y, button: "left", clickCount: 1 });
  expect(await run("document.title")).toBe("shadow");
  let did = await press("down");
  while (did === "scrolled") did = await press("down");
  expect(did).toBe("frame");
  expect(await run("tv.frame().id")).toBe("inner");
  await run("tv.entered()");
  await reach("end");
});

test.skipIf(!edge)("a frame without anything to use is passed", { timeout: 60_000 }, async () => {
  await reach("r1");
  let did = "";
  while (did !== "frame") did = await press("down");
  await run("tv.skip()");
  await reach("end");
});

test.skipIf(!edge)("a banner takes the focus once", { timeout: 60_000 }, async () => {
  await press("down");
  await run("addBanner()");
  await press("down");
  expect(await run("focused()")).toBe("refuse");
  await press("right");
  expect(await run("focused()")).toBe("accept");
  await press("up");
  expect(["refuse", "accept"]).not.toContain(await run("focused()"));
  await press("down");
  await run("document.getElementById('banner').remove()");
  expect(await press("down")).toMatch(/moved|scrolled/);
});

test.skipIf(!edge)("the pointer moves and pushes the edge", { timeout: 60_000 }, async () => {
  await run("tv.pointer(true)");
  const before = await run("tv.where()");
  await run("tv.point('down', true)");
  await pause(200);
  const after = await run("tv.where()");
  expect(after.y).toBeGreaterThan(before.y);
  expect(after.moving).toBe(true);
  await until(async () => ((await run("tv.where()")).down === 1 ? true : undefined));
  await run("tv.point('down', false)");
  expect(await run("tv.where()")).toMatchObject({ down: 0, moving: false });
  expect((await run("tv.at(100, 30)")).did).toBe("click");
});

test.skipIf(!edge)("the text of an article is read without the rest", { timeout: 60_000 }, async () => {
  const article = await run("tv.read()");
  expect(article.title).toBe("Un titre");
  expect(article.blocks[0].text).toContain("Premier lien");
});

test.skipIf(!edge)("what plays rests, and only that goes on", { timeout: 60_000 }, async () => {
  await run(`(async () => {
    const context = new AudioContext();
    for (const id of ["one", "two"]) {
      const media = document.createElement("audio");
      media.id = id;
      media.srcObject = context.createMediaStreamDestination().stream;
      document.body.append(media);
    }
    await document.getElementById("one").play();
  })()`);
  const paused = () => run(`["one", "two"].map((id) => document.getElementById(id).paused)`);
  expect(await paused()).toEqual([false, true]);
  await run("tv.rest(true)");
  await run("tv.rest(true)"); // again, for what starts meanwhile
  expect(await paused()).toEqual([true, true]);
  await run("tv.rest(false)");
  expect(await paused()).toEqual([false, true]);
});

test.skipIf(!edge)("a feed of videos goes one by one, and back returns to it", { timeout: 60_000 }, async () => {
  await pose("feed.html", "https://www.instagram.com/reels/");
  const at = () => run("Math.round(document.getElementById('feed').scrollTop / document.querySelector('article').offsetHeight)");
  expect(await press("down")).toBe("feed");
  await pause(600);
  expect(await at()).toBe(1);
  expect(await run("[...document.querySelectorAll('video')].map(({ muted }) => muted)")).toEqual([false, true, true]);
  expect(await run("tv.ok().did")).toBe("video");
  // What surrounds the video is used like any page.
  expect(await run("tv.back().did")).toBe("none");
  expect(await press("right")).toBe("aside");
  expect(await run("focused()")).toBe("like2");
  expect(await run("tv.back().did")).toBe("moved");
  expect(await press("left")).toBe("aside");
  expect(await run("focused()")).toBe("home");
  await run("tv.back()");
  expect(await press("up")).toBe("feed");
  await pause(600);
  expect(await at()).toBe(0);
  // Something to answer comes first.
  await run(`document.body.insertAdjacentHTML("beforeend", '<div id="login"><button id="later">Ignorer</button></div>')`);
  expect(await press("down")).toBe("moved");
  expect(await run("focused()")).toBe("later");
});

test.skipIf(!edge)("the other pages of these sites are usual ones", { timeout: 60_000 }, async () => {
  await pose("feed.html", "https://www.instagram.com/someone/");
  expect(await press("down")).not.toBe("feed");
});
