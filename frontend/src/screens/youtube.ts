import type { Messages } from "../i18n";
import type { Channel, ScreenView, Snapshot, Video } from "../types";
import { startingPanel, videoTile } from "./build";
import { buildGrid, type GridView } from "./twitch/view";

/** A channel opened from the row of subscriptions. */
export interface OpenChannel {
  channel: Channel;
  status: "loading" | "done" | "failed";
  videos: Video[];
}

export interface ChannelView extends ScreenView {
  grid?: GridView;
}

export function buildYouTubeChannel(open: OpenChannel | undefined, index: number, { apps }: Snapshot, t: Messages): ChannelView {
  const app = apps.find(({ source }) => source === "youtube");
  const name = app?.name ?? "YouTube";
  const view = { title: open?.channel.name ?? "", hue: app?.hue ?? 0, note: "" };
  if (app?.status === "starting") return { ...view, panel: startingPanel(name, t) };
  if (!open) return view;
  const back = { button: t.back, label: name };
  const { loading, offlineTitle, failedText, noVideos, noVideosText } = t.youtube;
  if (open.status === "loading") return { ...view, panel: { title: loading, text: "", busy: true, action: back } };
  if (open.status === "failed") {
    return { ...view, panel: { title: offlineTitle, text: failedText, action: { button: t.ok, label: t.retry } } };
  }
  if (open.videos.length === 0) return { ...view, panel: { title: noVideos, text: noVideosText, action: back } };
  const note = app?.status === "error" ? t.errors[app.reason || "launch-failed"](name) : "";
  return { ...view, note, grid: buildGrid({ items: open.videos, index }, "wide", true, (video) => videoTile(video, t)) };
}
