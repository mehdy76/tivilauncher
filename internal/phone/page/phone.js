import { apply } from "./look.js";
import { startTV } from "./tv.js";
import { language, words } from "./words.js";

const $ = (id) => document.getElementById(id);
const wait = (ms) => new Promise((done) => setTimeout(done, ms));
const post = (path, body) => fetch(path, { method: "POST", body });

apply();
document.documentElement.lang = language;
for (const element of document.querySelectorAll("[data-text]")) element.textContent = words[element.dataset.text];
for (const element of document.querySelectorAll("[data-label]")) element.ariaLabel = words[element.dataset.label];

// --- Signs: a picture on the remote. The words are for a screen reader, and for
// whoever taps the picture.

const pictures = {
  silent: "tv-off", refused: "blocked", denied: "mic-off", noMicrophone: "mic-off", holdOn: "hold",
  nothing_heard: "unheard", not_installed: "mic-off", busy: "blocked", failed: "blocked", done: "check",
};
let fading;

/** Shows a sign by the name of its words, or nothing. */
function sign(name, text = words[name] ?? words.codes[name] ?? "") {
  clearTimeout(fading);
  const button = $("sign");
  $("status").textContent = text;
  button.hidden = !name;
  if (!name) return;
  button.querySelector("use").setAttribute("href", `#i-${pictures[name]}`);
  button.ariaLabel = text;
  button.classList.toggle("wrong", name !== "done");
  // The TV is still silent later; the rest is over.
  if (name !== "silent") fading = setTimeout(sign, name === "done" ? 2000 : 8000);
}
$("sign").addEventListener("click", () => explain($("sign").ariaLabel));

/** Without a text, tells how to install. */
function explain(text = "") {
  $("why").textContent = text;
  $("why").hidden = !text;
  $("steps").hidden = !!text;
  $("help").showModal();
}
$("install").addEventListener("click", () => explain());
$("understood").addEventListener("click", () => $("help").close());

/** The PC answered, but did not do it. */
class Refused extends Error {}

async function order(path, body) {
  const response = await post(path, body);
  if (response.status === 401) showPairing();
  if (!response.ok) throw new Refused(`${path}: ${response.status}`);
  return response;
}
const complain = (error) => sign(error instanceof Refused ? "refused" : "silent");

// --- Pairing

function showPairing(why = "") {
  $("paired").hidden = $("writing").hidden = true;
  if ($("sheet").open) $("sheet").close();
  $("pairing").hidden = false;
  $("refused").textContent = why;
}

async function pair(code) {
  const response = await post("pair", code);
  if (response.ok) start();
  else showPairing(response.status === 429 ? words.tooMany : words.wrong);
}
$("pairing").addEventListener("submit", (event) => {
  event.preventDefault();
  pair($("code").value.trim()).catch(() => showPairing(words.silent));
});

function start() {
  $("pairing").hidden = true;
  $("paired").hidden = false;
  if (!document.querySelector("link[rel=manifest]")) {
    // Only given to a paired phone: it tells the installed page how to pair.
    const manifest = document.createElement("link");
    manifest.rel = "manifest";
    manifest.crossOrigin = "use-credentials";
    manifest.href = "manifest";
    document.head.append(manifest);
  }
  // The steps are those of an iPhone.
  $("install").hidden = navigator.standalone !== false;
  follow();
  startTV(order, press);
}

// --- Keys

/** Sends a key, and reports whether the TV took it. */
async function press(key) {
  try {
    await order(`key/${key}`);
    if ($("sign").classList.contains("wrong")) sign();
    return true;
  } catch (error) {
    complain(error);
    return false;
  }
}

for (const button of document.querySelectorAll("[data-key]")) {
  let held = 0; // changes with each press, which ends the previous one
  const own = button.dataset.key;
  const long = button.dataset.hold;
  let pending; // of a button that can be held: neither press is sent yet
  button.addEventListener("pointerdown", async (event) => {
    button.setPointerCapture(event.pointerId);
    button.classList.add("held");
    const mine = ++held;
    if (long) {
      clearTimeout(pending);
      pending = setTimeout(() => {
        pending = undefined;
        press(long);
      }, 500);
      return;
    }
    let ok = await press(own);
    if (!("repeat" in button.dataset)) return;
    await wait(400);
    while (ok && held === mine) {
      ok = await press(own); // one at a time: nothing piles up on a slow network
      await wait(80);
    }
  });
  for (const type of ["pointerup", "pointercancel", "lostpointercapture"]) {
    button.addEventListener(type, () => {
      // Still pending on release: a short press. A cancelled one sends nothing.
      if (type === "pointerup" && pending) press(own);
      clearTimeout(pending);
      pending = undefined;
      held++;
      button.classList.remove("held");
    });
  }
  // From a keyboard or a screen reader, without a pointer.
  button.addEventListener("click", (event) => event.detail === 0 && press(own));
}
document.addEventListener("contextmenu", (event) => event.target.tagName !== "INPUT" && event.preventDefault());

// --- Text. In "line" mode both sides show the same line; otherwise it is sent
// at once.

const input = $("line");
const quiet = 600; // the TV may still be telling what was typed before
let tv = { mode: "", value: "", address: false };
let edited = 0;
let composing = false;
let socket;

function follow() {
  if (socket && socket.readyState <= WebSocket.OPEN) return;
  const opened = (socket = new WebSocket(new URL("line", location.href.replace(/^http/, "ws"))));
  opened.onmessage = ({ data }) => show(JSON.parse(data));
  opened.onclose = async () => {
    await wait(1500);
    if (socket !== opened || document.hidden || $("paired").hidden) return;
    // Tells apart a TV that is off and a phone that it forgot.
    order("ping").then(follow, (error) => {
      complain(error);
      opened.onclose();
    });
  };
}
document.addEventListener("visibilitychange", () => {
  if (!document.hidden && !$("paired").hidden && socket?.readyState > WebSocket.OPEN) {
    sign();
    order("ping").then(follow, complain);
  }
});

function openLine(open) {
  $("writing").hidden = !open;
  $("keyboard").ariaExpanded = String(open);
}
$("keyboard").addEventListener("click", () => {
  openLine(true);
  input.focus(); // in the tap itself, or an iPhone does not show its keyboard
});
$("close").addEventListener("click", () => openLine(false));

function show(next) {
  const changed = next.mode !== tv.mode;
  tv = next;
  if (changed) {
    const names = { line: "sendLine", order: "sendOrder", app: "sendApp" };
    input.ariaLabel = words[next.mode];
    $("send").ariaLabel = words[names[next.mode]];
    $("send").querySelector("use").setAttribute("href", next.mode === "line" ? "#i-check" : "#i-send");
    $("erase").hidden = next.mode !== "app";
    for (const id of ["writing", "keyboard"]) $(id).classList.toggle("wanted", next.mode === "line");
    openLine(next.mode === "line");
    input.value = "";
    edited = 0;
  }
  input.inputMode = next.address ? "url" : "text";
  input.autocapitalize = next.address ? "none" : "sentences";
  input.enterKeyHint = next.mode === "line" ? "done" : "send";
  mirror();
}

/** Shows what the TV holds, unless this phone is changing it. */
function mirror() {
  if (tv.mode !== "line" || composing) return;
  const left = edited + quiet - Date.now();
  if (left > 0) return void setTimeout(mirror, left);
  if (input.value !== tv.value) input.value = tv.value;
}

// One request at a time, with the latest text.
let wanted;
let writing = Promise.resolve();
function write(text, done) {
  wanted = { text, done };
  writing = writing.catch(() => {}).then(async () => {
    if (!wanted) return;
    const now = wanted;
    wanted = undefined;
    await order("text", JSON.stringify(now));
  });
  return writing;
}

input.addEventListener("compositionstart", () => (composing = true));
input.addEventListener("compositionend", () => (composing = false));
input.addEventListener("input", () => {
  if (tv.mode !== "line") return;
  edited = Date.now();
  write(input.value, false).catch(complain);
});
$("writing").addEventListener("submit", async (event) => {
  event.preventDefault();
  const text = input.value;
  if (!text && tv.mode !== "line") return input.focus();
  try {
    await write(text, true);
    if (tv.mode !== "line") {
      input.value = "";
      sign("done");
    }
    input.blur();
    // Several texts may follow each other in an application.
    if (tv.mode !== "app") openLine(false);
  } catch (error) {
    complain(error);
  }
});

// --- Microphone

let audio, recorder;
let sending = Promise.resolve(); // one piece after the other, to keep their order
let listening = false;

const openMicrophone = () =>
  navigator.mediaDevices.getUserMedia({
    audio: { channelCount: 1, echoCancellation: false, noiseSuppression: true, autoGainControl: true },
  });

function failed(error) {
  if (error instanceof Refused) return sign("refused");
  if (error instanceof TypeError) return sign("silent"); // of fetch
  sign(error.name === "NotAllowedError" ? "denied" : "noMicrophone");
}

// A tap, not a hold: the browser asks for permission, and only lets sound start
// after a tap.
$("enable").addEventListener("click", async () => {
  if (!navigator.mediaDevices) return sign("noMicrophone");
  $("enable").disabled = true;
  try {
    audio ??= new AudioContext({ sampleRate: 16000 });
    const resumed = audio.resume();
    const stream = await openMicrophone();
    for (const track of stream.getTracks()) track.stop();
    await resumed;
    if (audio.sampleRate !== 16000) throw new Error("sample rate");
    await audio.audioWorklet.addModule("worklet.js");
    recorder = new AudioWorkletNode(audio, "recorder");
    recorder.connect(audio.destination); // silent, but unconnected it may not run
    recorder.port.onmessage = ({ data }) => {
      if (!listening) return;
      talk.style.setProperty("--level", loudness(data));
      sending = sending.then(() => post("voice/sound", data)).catch(() => {});
    };
    $("enable").hidden = true;
    $("talk").hidden = false;
    sign();
  } catch (error) {
    failed(error);
  }
  $("enable").disabled = false;
});

const talk = $("talk");

/** From 0 to 1, for a piece of 16-bit sound. */
function loudness(data) {
  let peak = 0;
  for (const sample of new Int16Array(data)) peak = Math.max(peak, Math.abs(sample));
  return Math.min(1, Math.sqrt(peak / 16000)).toFixed(2);
}

const letGo = new Set();
let holding = false;
let busy = false;
const released = () => new Promise((resolve) => (holding ? letGo.add(resolve) : resolve()));

talk.addEventListener("pointerdown", async (event) => {
  if (busy) return;
  busy = holding = true;
  talk.setPointerCapture(event.pointerId);
  talk.classList.add("held");
  let stream, source;
  try {
    await audio.resume(); // iOS interrupts it after a call or in the background
    stream = await openMicrophone();
    if (!holding) return sign("holdOn");
    await order("voice/start");
    source = audio.createMediaStreamSource(stream);
    listening = true;
    source.connect(recorder);
    sign();
    $("status").textContent = words.speak;
    talk.classList.add("listening");
    await released();
    await wait(150); // the last syllable
    listening = false;
    for (const track of stream.getTracks()) track.stop();
    talk.classList.replace("listening", "thinking");
    $("status").textContent = words.thinking;
    await sending;
    const { text, code } = await (await order("voice/stop")).json();
    if (text) sign("done", words.said(text));
    else sign(code in words.codes ? code : "failed");
  } catch (error) {
    failed(error);
  } finally {
    listening = false;
    source?.disconnect();
    for (const track of stream?.getTracks() ?? []) track.stop();
    talk.classList.remove("held", "listening", "thinking");
    busy = false;
  }
});
for (const type of ["pointerup", "pointercancel", "lostpointercapture"]) {
  talk.addEventListener(type, () => {
    holding = false;
    for (const resolve of letGo) resolve();
    letGo.clear();
  });
}

// --- Start: paired already, or with the code after the # of the address

const code = location.hash.slice(1);
history.replaceState(null, "", location.pathname);
try {
  if ((await post("ping")).ok) start();
  else if (code) await pair(code);
  else showPairing();
} catch {
  showPairing(words.silent);
}
