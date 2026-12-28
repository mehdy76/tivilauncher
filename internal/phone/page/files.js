// The files of the PC: to look through, to take, to send, to rename and to delete. The
// PC decides what a phone may see, and the user allows it on the TV first.

import { el, icon } from "./dom.js";
import { size } from "./format.js";
import { button, chips, heading, message, round } from "./screens.js";
import { language, words } from "./words.js";

const text = words.tv.files;
const { compare } = new Intl.Collator(language, { numeric: true });
const page = 150; // rows drawn at once: a folder may have thousands

export const fresh = () => ({ start: null, volumes: {}, levels: [], listing: null, sort: "name", rows: page, failed: false, sending: null });

// A path that starts with "/" is one of Linux: "/" separates, capitals matter, and
// "\" may be in a name.
const linux = (path) => path.startsWith("/");
const separator = (path) => (linux(path) ? "/" : "\\");
export const joined = (folder, name) => folder + (folder.endsWith(separator(folder)) ? "" : separator(folder)) + name;
export const nameOf = (path) => path.split(separator(path)).filter(Boolean).at(-1) ?? path;
// Where Linux mounts the disks that come and go.
const inMedia = (path) => /^\/(media|run\/media|mnt)(\/|$)/.test(path);

/** A drive of Windows has a letter. That of Linux without a name is the home of the user. */
export function driveName({ path, type }, label) {
  if (!linux(path)) return `${label || text.drive[type]} (${path.slice(0, 2)})`;
  return label || (type === "fixed" && !inMedia(path) ? text.homeFolder : text.drive[type]);
}

/** A favourite whose drive is not there. */
export function isAway(path, drives) {
  if (linux(path)) return inMedia(path) && !drives.some((drive) => path === drive.path || path.startsWith(joined(drive.path, "")));
  return path[1] === ":" && !drives.some((drive) => drive.path.slice(0, 2).toLowerCase() === path.slice(0, 2).toLowerCase());
}
const bytes = (value) => (value < 1000 ? `${value} ${text.byte}` : size(value, 1024));

/** "film" and ".mkv", as on the TV. */
export function parts({ name, kind }) {
  const dot = name.lastIndexOf(".");
  return kind === "folder" || dot <= 0 || name.length - dot > 7 ? [name, ""] : [name.slice(0, dot), name.slice(dot)];
}

/** Folders first. */
export function arranged(entries, by) {
  const names = (a, b) => compare(a.name, b.name);
  const orders = { name: names, date: (a, b) => b.modified - a.modified || names(a, b), size: (a, b) => b.size - a.size || names(a, b) };
  return [...entries].sort((a, b) => (b.kind === "folder") - (a.kind === "folder") || orders[by](a, b));
}

/** A name that any disk takes, for a file that a phone named. */
export const cleaned = (name) => name.replace(/[\\/:*?"<>|\u0000-\u001f]/g, "_").replace(/^[\s.]+|[\s.]+$/g, "") || "fichier";

// --- What a finger does

/** The actions of the screen. tools are those of tv.js. */
export function filing({ state, draw, module, note, act }) {
  const ask = (method, argument = {}) => module("files", `phone-${method}`, argument);
  let request = 0; // only the answer to the latest one counts
  let transfer = null; // what sends a file

  async function load() {
    const { files } = state;
    const mine = ++request;
    const level = files.levels.at(-1);
    Object.assign(files, { failed: false });
    draw();
    try {
      const answer = await (level ? ask("list", { path: level.path }) : ask("start"));
      if (mine !== request) return;
      if (level) files.listing = answer;
      else {
        files.start = answer;
        for (const { path } of answer.drives) {
          ask("drive", { path }).then((volume) => {
            files.volumes[path] = volume;
            draw();
          }, () => {});
        }
      }
    } catch {
      if (mine === request) files.failed = true;
    }
    if (mine === request) draw();
  }

  /** Changes a file, and tells in its sheet why it could not. */
  async function alter(sheet, method, argument, done) {
    if (sheet.busy) return;
    act.change(sheet, { busy: true, problem: "" });
    const outcome = await ask(method, { path: sheet.path, ...argument }).catch(() => "failed");
    act.change(sheet, { busy: false });
    if (outcome === "permanent") return act.change(sheet, { step: "forever" });
    if (outcome !== "ready") return act.change(sheet, { problem: text.refused[outcome] ?? text.refused.failed });
    if (state.sheet === sheet) act.hide();
    note(done);
    void load();
  }

  /** One file. The name and the folder are not in the address. */
  const put = (file, folder, name, sending) => new Promise((done, failed) => {
    transfer = new XMLHttpRequest();
    transfer.open("PUT", "file");
    transfer.setRequestHeader("X-Folder", encodeURIComponent(folder));
    transfer.setRequestHeader("X-Name", encodeURIComponent(name));
    transfer.setRequestHeader("X-Modified", String(file.lastModified || 0));
    transfer.upload.onprogress = ({ loaded, total }) => {
      sending.share = total ? loaded / total : 0;
      draw();
    };
    transfer.onload = () => (transfer.status === 200 ? done(JSON.parse(transfer.responseText).status) : failed(new Error(String(transfer.status))));
    transfer.onerror = transfer.onabort = () => failed(new Error("not sent"));
    transfer.send(file);
  });

  async function send(chosen, folder) {
    const { files } = state;
    const sending = { at: 0, count: chosen.length, name: "", share: 0, stopped: false };
    files.sending = sending;
    // The screen that goes off would stop the page, and what it sends.
    const awake = await navigator.wakeLock?.request("screen").catch(() => null);
    let [sent, problem] = [0, ""];
    for (const file of chosen) {
      if (sending.stopped) break;
      const name = cleaned(file.name);
      Object.assign(sending, { at: sending.at + 1, name, share: 0 });
      draw();
      try {
        const room = await ask("room", { path: folder, name, size: file.size });
        const status = sending.stopped ? "stopped" : room === "ready" ? await put(file, folder, name, sending) : room;
        if (status === "ready") sent++;
        else if (status !== "stopped") problem = `${name} : ${text.refused[status] ?? text.refused.failed}`;
      } catch {
        if (!sending.stopped) problem = text.notSent(name);
      }
    }
    transfer = null;
    awake?.release();
    files.sending = null;
    if (problem) note(problem, true);
    else if (sent) note(text.sent(sent));
    if (state.view === "files" && files.levels.at(-1)?.path === folder) void load();
    else draw();
  }

  return {
    openFiles() {
      state.files = { ...fresh(), sending: state.files.sending, sort: state.files.sort };
      void load();
    },
    reload: load,
    folder(path, name) {
      const { files } = state;
      Object.assign(files, { levels: [...files.levels, { path, name, top: 0 }], listing: null, rows: page });
      document.getElementById("screen").scrollTop = 0;
      void load();
    },
    up() {
      const { files } = state;
      if (!files.levels.length) return act.leave();
      Object.assign(files, { levels: files.levels.slice(0, -1), listing: null, rows: page });
      void load();
    },
    moreFiles() {
      const { files } = state;
      if (!files.listing || files.rows >= files.listing.entries.length) return;
      files.rows += page;
      draw();
    },
    about: (entry, path) => act.show({ kind: "file", entry, path, step: "", busy: false, problem: "" }),
    async watch(sheet) {
      act.change(sheet, { busy: true, problem: "" });
      const { status } = await act.onTV(sheet.path).catch(() => ({ status: "failed" }));
      act.change(sheet, { busy: false, problem: status === "ready" ? "" : status === "engine" ? text.engine : (text.refused[status] ?? text.refused.failed) });
      if (status !== "ready") return;
      if (state.sheet === sheet) act.hide();
      note(words.tv.started);
    },
    async take(sheet) {
      act.change(sheet, { busy: true, problem: "" });
      const { status, ticket } = await ask("offer", { path: sheet.path }).catch(() => ({ status: "failed" }));
      act.change(sheet, { busy: false, problem: status === "ready" ? "" : (text.refused[status] ?? text.refused.failed) });
      if (status !== "ready") return;
      const link = el("a", { href: `file/${ticket}`, download: sheet.entry.name });
      document.body.append(link);
      link.click();
      link.remove();
      act.hide();
      note(text.taking);
    },
    rename(sheet, value) {
      const [stem, ending] = parts(sheet.entry);
      const name = value.trim();
      if (name === stem) return act.change(sheet, { step: "" });
      return alter(sheet, "rename", { name: name + ending }, text.renamed);
    },
    erase: (sheet) => alter(sheet, "delete", { forever: sheet.step === "forever" }, text.deleted),
    pick() {
      const folder = state.files.levels.at(-1)?.path;
      if (!folder || state.files.sending) return;
      const input = el("input", { type: "file", multiple: true, hidden: true });
      input.addEventListener("change", () => {
        input.remove();
        if (input.files.length) void send([...input.files], folder);
      });
      input.addEventListener("cancel", () => input.remove());
      document.body.append(input);
      input.click();
    },
    stopSending() {
      if (state.files.sending) state.files.sending.stopped = true;
      transfer?.abort();
    },
  };
}

// --- Drawing

const day = (at) => (at ? new Date(at).toLocaleDateString(language, { day: "numeric", month: "short", year: "numeric" }) : "");
const line = (at, picture, name, details, onclick, more, wrong) =>
  el("li", { "data-at": at }, button("line", { onclick }, icon(picture), el("span", { class: "facts" }, el("b", {}, name), details && el("small", { class: wrong ? "wrong" : undefined }, details))), more);
const group = (title, lines) => lines.length > 0 && el("section", { "data-at": title }, el("h2", {}, title), el("ul", { class: "list files" }, lines));

function starting({ start, volumes }, act) {
  const drives = start.drives.map(({ path, type }) => {
    const volume = volumes[path];
    const name = driveName({ path, type }, volume?.label);
    const ready = volume?.status === "ready";
    const details = !volume ? words.tv.loading : ready ? text.free(bytes(volume.free), bytes(volume.total)) : text.state[volume.status];
    return line(path, `drive-${type}`, name, details, () => act.folder(path, name), false, volume && !ready);
  });
  const favourites = start.favourites.map((path) => {
    const away = isAway(path, start.drives);
    return line(path, "folder", nameOf(path), away ? text.away : path, () => act.folder(path, nameOf(path)), false, away);
  });
  const places = start.places.map(({ id, path }) => line(path, `place-${id}`, text.place[id], "", () => act.folder(path, text.place[id])));
  return [group(text.favourites, favourites), group(text.places, places), group(text.drives, drives)];
}

function listed({ levels, listing, sort, rows }, act) {
  const { path } = levels.at(-1);
  if (listing.status !== "ready") return [message(text.problems[listing.status] ?? text.problems.failed), button("message", { onclick: act.reload }, words.tv.retry)];
  if (!listing.entries.length) return [message(text.empty)];
  const all = arranged(listing.entries, sort);
  return [
    chips(Object.entries(text.sorts), sort, act.sortFiles),
    listing.cut && el("p", { class: "summary" }, text.cut(all.length)),
    el("ul", { class: "list files" }, all.slice(0, rows).map((entry) => {
      const [folder, at] = [entry.kind === "folder", joined(path, entry.name)];
      const details = [!folder && bytes(entry.size), day(entry.modified)].filter(Boolean).join(" · ");
      const about = () => act.about(entry, at);
      return line(entry.name, entry.kind, entry.name, details, folder ? () => act.folder(at, entry.name) : about, folder && round("more", `${text.options} : ${entry.name}`, about));
    })),
    all.length > rows && button("message", { onclick: act.moreFiles }, words.tv.more),
  ];
}

const progress = ({ at, count, name, share }, act) => el("div", { class: "sending", role: "status" },
  el("span", { class: "facts" }, el("b", {}, count > 1 ? text.sendingOf(at, count) : text.sending), el("small", {}, name), el("span", { class: "bar", "--share": `${share * 100}%` })),
  round("close", text.stop, act.stopSending));

export function exploring(state, act) {
  const { tv, files } = state;
  const level = files.levels.at(-1);
  const parts = [heading(level?.name ?? text.title, act, round("back", words.tv.back, act.up))];
  if (!tv) parts.push(message(words.tv.loading));
  else if (!tv.modules.files?.phones) parts.push(message(text.off));
  else {
    if (files.levels.length > 1) parts.push(el("p", { class: "summary" }, files.levels.slice(0, -1).map(({ name }) => name).join(" › ")));
    if (files.sending) parts.push(progress(files.sending, act));
    else if (level && files.listing?.status === "ready") parts.push(button("link", { onclick: act.pick }, icon("send"), text.send));
    if (files.failed) parts.push(button("message", { onclick: act.reload }, words.tv.failed));
    else if (level ? !files.listing : !files.start) parts.push(message(words.tv.loading));
    else parts.push(...(level ? listed(files, act) : starting(files, act)));
  }
  return el("div", { class: "page", "data-at": `files ${level?.path ?? ""}` }, parts.filter(Boolean));
}

export function fileSheet(sheet, _, act) {
  const { entry, path, step, busy, problem } = sheet;
  const folder = entry.kind === "folder";
  const parted = parts(entry);
  const title = { "": entry.name, rename: text.rename, delete: text.ask, forever: text.ask }[step];
  const children = [el("header", {}, el("h1", {}, title), round("close", words.tv.close, act.hide))];
  if (step) children.push(el("p", { class: "summary name-of" }, entry.name));
  const wrong = problem && el("p", { class: "message wrong", role: "alert" }, problem);
  if (step === "rename") {
    children.push(el("form", {
      class: "naming",
      onsubmit: (event) => {
        event.preventDefault();
        act.rename(sheet, event.target.querySelector("input").value);
      },
    },
    el("span", { class: "search" }, el("input", { value: parted[0], "aria-label": text.newName, autocomplete: "off", maxlength: 240, required: true }), parted[1] && el("small", {}, parted[1])),
    wrong, el("button", { type: "submit", class: "cap wide", disabled: busy }, text.rename)));
  } else if (step) {
    children.push(el("p", {}, step === "forever" ? text.forever : folder ? text.folderToBin : text.toBin), wrong,
      button("cap wide", { onclick: () => act.change(sheet, { step: "", problem: "" }) }, text.cancel),
      button("link danger", { disabled: busy, onclick: () => act.erase(sheet) }, icon("trash"), step === "forever" ? text.deleteForever : text.delete));
  } else {
    const facts = [[text.type, text.kind[entry.kind]], !folder && [text.size, bytes(entry.size)], entry.modified && [text.modified, day(entry.modified)], [text.where, path.slice(0, path.length - entry.name.length)]].filter(Boolean);
    children.push(el("dl", {}, facts.map(([name, value]) => el("div", {}, el("dt", {}, name), el("dd", {}, value)))), wrong,
      entry.kind === "video" && button("cap wide", { disabled: busy, onclick: () => act.watch(sheet) }, icon("play"), words.tv.play),
      !folder && button(entry.kind === "video" ? "link" : "cap wide", { disabled: busy, onclick: () => act.take(sheet) }, icon("down"), text.take),
      el("div", { class: "links" }, button("link", { onclick: () => act.change(sheet, { step: "rename", problem: "" }) }, icon("pen"), text.rename),
        button("link danger", { onclick: () => act.change(sheet, { step: "delete", problem: "" }) }, icon("trash"), text.delete)));
  }
  return el("div", { class: "page", "data-at": step }, children.filter(Boolean));
}
