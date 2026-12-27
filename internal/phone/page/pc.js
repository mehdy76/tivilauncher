// What the PC is doing: its disks and network cards, each with its two last
// minutes. Read only: nothing of its programs, and nothing to change.

import { el, icon } from "./dom.js";
import { heading, message, round } from "./screens.js";
import { language, words } from "./words.js";

const text = words.tv;
const { pc } = text;
/** Two minutes, one point for each look. */
const points = 48;
const number = (value, digits = 0) => new Intl.NumberFormat(language, { maximumFractionDigits: digits }).format(value);
const absent = "—";

function scaled(value, step, units) {
  let unit = 0;
  while (value >= step * 0.999 && unit < units.length - 1) [value, unit] = [value / step, unit + 1];
  return `${number(value, value < 100 && unit > 1 ? 1 : 0)}\u00a0${units[unit]}`;
}
const known = (value, format) => (typeof value === "number" ? format(value) : absent);
// As on the TV: sizes of 1024, rates of 1000, those of a network in bits.
const bytes = (value) => known(value, (n) => scaled(n, 1024, [pc.byte, ...text.units]));
const rate = (value) => known(value, (n) => text.perSecond(scaled(n, 1000, [pc.byte, ...text.units])));
const bits = (value) => known(value, (n) => scaled(n * 8, 1000, ["bit/s", "kbit/s", "Mbit/s", "Gbit/s"]));
const percent = (value) => known(value, (n) => text.percent(number(n, n < 10 ? 1 : 0)));

/** A new answer of the TV added to what was seen. What is gone is forgotten. */
export function looked(before, sample, now) {
  // After a pause, the past does not follow on.
  const old = before && now - before.at < 8000 ? before.lines : {};
  const lines = {};
  const push = (key, a, b) => {
    const [first, second] = old[key] ?? [[], []];
    lines[key] = [[...first, a].slice(-points), [...second, b].slice(-points)];
  };
  for (const card of sample.networks ?? []) push(`n${card.id}`, card.down, card.up);
  for (const disk of sample.disks ?? []) push(`d${disk.id}`, disk.read, disk.write);
  return { sample, lines, at: now };
}

/** The line of a series in a box of 47 by 100, the newest at the right. */
export function trace(line, max) {
  let drawn = "";
  let running = false;
  line.forEach((value, i) => {
    if (typeof value !== "number") return void (running = false);
    const x = points - line.length + i;
    drawn += `${running ? "L" : "M"}${x} ${Math.round(100 - Math.min(1, value / max) * 96)} `;
    running = true;
  });
  return drawn.trim();
}

function shape(name, attributes, ...children) {
  const node = document.createElementNS("http://www.w3.org/2000/svg", name);
  for (const [key, value] of Object.entries(attributes)) node.setAttribute(key, value);
  node.append(...children);
  return node;
}

function graph([first, second], floor) {
  const max = Math.max(floor, ...first.map((v) => v ?? 0), ...second.map((v) => v ?? 0));
  return shape("svg", { class: "graph", viewBox: `0 0 ${points - 1} 100`, preserveAspectRatio: "none", "aria-hidden": "true" },
    shape("path", { d: trace(first, max) }), shape("path", { d: trace(second, max), class: "dashed" }));
}

const legend = (first, a, second, b) =>
  el("p", { class: "legend" }, el("span", {}, el("i", {}), `${first} `, el("b", {}, a)), el("span", {}, el("i", { class: "dashed" }), `${second} `, el("b", {}, b)));

const card = (one, lines) => el("li", { "data-at": `n${one.id}`, class: "device" },
  el("b", {}, one.name),
  el("small", {}, [pc.kinds[one.type] ?? one.type, one.connected ? pc.connected : pc.disconnected, one.link !== null && bits(one.link / 8), one.ip].filter(Boolean).join(" · ")),
  el("small", {}, one.model),
  // An unplugged card has nothing to draw.
  one.connected && [legend(pc.down, bits(one.down), pc.up, bits(one.up)), graph(lines, 125_000)]);

function disk(one, lines) {
  const room = typeof one.free === "number" && one.total > 0;
  return el("li", { "data-at": `d${one.id}`, class: "device" },
    el("b", {}, one.model || pc.disk),
    el("small", {}, [one.drives?.join(" "), bytes(one.size), room && pc.freeOf(bytes(one.free), bytes(one.total))].filter(Boolean).join(" · ")),
    room && el("span", { class: "bar", "--share": `${Math.round(100 - (100 * one.free) / one.total)}%` }),
    legend(pc.read, rate(one.read), pc.write, rate(one.write)),
    graph(lines, 1_000_000));
}

export function machine(state, act) {
  const parts = [heading(pc.title, act, state.mode !== "tabs" && round("back", text.back, act.leave))];
  const seen = state.pc;
  if (state.pcFailed) parts.push(message(text.notDone));
  if (!seen) return el("div", { class: "page", "data-at": "pc" }, parts, !state.pcFailed && message(text.loading));
  const { sample, lines } = seen;
  const { memory, gpu } = sample;
  parts.push(
    el("p", { class: "summary" }, sample.host),
    el("dl", {}, [
      [pc.cpu, percent(sample.cpu)],
      [pc.memory, memory ? pc.of(bytes(memory.used), bytes(memory.total)) : absent],
      [pc.gpu, percent(gpu?.load)],
    ].map(([name, value]) => el("div", {}, el("dt", {}, name), el("dd", {}, value)))),
    el("h2", {}, pc.network),
    sample.networks?.length ? el("ul", { class: "list" }, sample.networks.map((one) => card(one, lines[`n${one.id}`]))) : message(pc.noNetwork),
    el("h2", {}, pc.disks),
    el("ul", { class: "list" }, (sample.disks ?? []).map((one) => disk(one, lines[`d${one.id}`]))),
  );
  return el("div", { class: "page", "data-at": "pc" }, parts);
}
