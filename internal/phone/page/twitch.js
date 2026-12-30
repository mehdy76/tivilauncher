// Twitch beyond the channels that are followed: everything live, the categories, a
// search, and the page of a channel.

import { el, icon } from "./dom.js";
import { clock, many } from "./format.js";
import { writing } from "./control.js";
import { button, channels, chips, heading, message, picture, round, row, searching, starting, streams, tile } from "./screens.js";
import { words } from "./words.js";

const text = words.tv;

const category = (one, act) =>
  button("tile tall", { "data-at": one.id, onclick: () => act.browse("live", { category: one }) },
    el("span", { class: "frame" }, picture(one.boxArt, "art")), el("b", {}, one.name));

/** A channel that is followed, live or not. */
const line = (channel, act) =>
  el("li", { "data-at": channel.id }, button("line", { onclick: () => act.channel(channel) }, picture(channel.avatar, "avatar"),
    el("span", { class: "facts" }, el("b", {}, channel.name),
      channel.live ? el("small", {}, el("span", { class: "live" }), [channel.live.game, many(channel.live.viewers)].filter(Boolean).join(" · ")) : el("small", {}, text.offline))));

const grid = (kind, tiles) => el("div", { class: `grid ${kind}` }, tiles);

function results({ channels: found, categories }, act) {
  const rows = [
    row(text.twitchFound.channels, channels(found, act)),
    row(text.twitchFound.categories, (categories ?? []).map((one) => category(one, act))),
  ].filter(Boolean);
  return rows.length ? rows : [message(text.noResult)];
}

export function browsing(state, act) {
  const { twitch, tv } = state;
  const { list, words: wanted } = twitch;
  const back = () => (twitch.before ? act.unbrowse() : wanted ? act.browse("live") : act.leave());
  const parts = [heading(twitch.category?.name ?? "Twitch", act, round("back", text.back, back))];
  const status = text.twitchStatus[tv?.twitch.status];
  if (status) return el("div", { class: "page", "data-at": "twitch" }, parts, message(status));

  if (!twitch.category) {
    parts.push(searching("channel", text.searchTwitch, wanted, (value) => act.browse("live", { words: value })));
    parts.push(wanted ? el("h2", { class: "alone" }, text.results(wanted)) : chips(Object.entries(text.twitchLists), list, (id) => act.browse(id)));
  }
  const items = list === "following" && !wanted ? (tv?.twitch.items ?? []) : twitch.items;
  if (wanted) {
    if (items) parts.push(...results(items, act));
  } else if (items?.length) {
    parts.push(
      list === "categories" ? grid("", items.map((one) => category(one, act)))
        : list === "channels" ? el("ul", { class: "list" }, items.map((one) => line(one, act)))
        : grid("streams", streams(items, act)));
  }
  if (twitch.busy) parts.push(message(text.loading));
  else if (twitch.failed) parts.push(button("message", { onclick: act.browseMore }, text.failed));
  else if (!wanted && twitch.cursor) parts.push(button("message", { onclick: act.browseMore }, text.more));
  else if (!wanted && items?.length === 0) parts.push(message(text.twitchEmpty[list]));
  return el("div", { class: "page", "data-at": "twitch" }, parts);
}

const recording = (what, video, act) => {
  const details = [clock(Math.round(video.seconds)), new Date(video.published ?? video.created).toLocaleDateString(document.documentElement.lang, { day: "numeric", month: "short" }), video.creator].filter(Boolean).join(" · ");
  return tile({ at: video.id, image: video.thumbnail, title: video.title, details, onclick: () => act.show({ kind: "media", source: "twitch", what, item: { id: video.id, title: video.title, image: video.thumbnail }, details }) });
};

export function channelSheet(sheet, { tv }, act) {
  const { known, channel, videos, clips } = sheet;
  // Until Twitch answers, a list of live channels has told that this one is.
  const live = channel ? channel.live : known.viewers !== undefined ? known : known.live;
  const now = typeof live === "object" ? live : null;
  const image = now?.thumbnail || channel?.offlineImage;
  const parts = [
    el("header", {}, picture(channel?.avatar || known.avatar, "avatar"),
      el("div", { class: "facts" }, el("h1", {}, channel?.name ?? known.name),
        el("small", {}, live && el("span", { class: "live" }), live ? [text.live, now && many(now.viewers)].filter(Boolean).join(" · ") : channel || known.live === false || known.live === null ? text.offline : "")),
      round("close", text.close, act.hide)),
    image && el("span", { class: "frame" }, picture(image)),
  ];
  if (live) parts.push(el("div", {}, el("p", {}, now?.title || known.title), el("p", { class: "summary" }, now?.game || known.game)), ...starting(sheet, known.login, tv, act),
    channel && writing("chat", text.control.chat, "send", (value) => act.sayOnTwitch(channel.id, value), { maxlength: 500 }));
  if (sheet.failed) parts.push(button("message", { onclick: () => act.channel(known) }, text.failed));
  else if (!channel) parts.push(message(text.loading));
  else {
    if (channel.gameId) {
      parts.push(button("link", { onclick: () => { act.hide(); act.go("twitch"); act.browse("live", { category: { id: channel.gameId, name: channel.game } }); } }, icon("search"), channel.game));
    }
    if (channel.description) parts.push(el("p", { class: "summary" }, channel.description));
    if (!videos || !clips) parts.push(message(text.loading));
    else if (!videos.length && !clips.length) parts.push(message(text.noVideo));
    parts.push(row(text.pastVideos, (videos ?? []).map((one) => recording("video", one, act))), row(text.clips, (clips ?? []).map((one) => recording("clip", one, act))));
  }
  return el("div", { class: "page", "data-at": known.login }, parts.filter(Boolean));
}
