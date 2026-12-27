import type { Messages } from "../i18n";
import { modules } from "../modules";
import type { Snapshot } from "../types";
import type { AssistantTexts } from "./assistant.fr";

const most = 4;
/** Longer, a name does not fit on its line. */
const longest = 40;

/** What to say, from what this TV has now: names teach more than general examples. */
export function suggestions(snapshot: Snapshot, text: AssistantTexts, t: Messages): string[] {
  const { news, youtube, jellyfin, twitch } = snapshot;
  const { suggest } = text;
  const short = (name: string | undefined) => (name && name.length <= longest ? name : "");
  const channel = short(youtube.items.recent?.find(({ live }) => !live)?.channel);
  const title = short(jellyfin.items.resume?.[0]?.title);
  const stream = short(twitch.items?.[0]?.name);
  const own = [
    title && suggest.resume(title),
    channel && suggest.channel(channel),
    !title || !channel ? stream && suggest.stream(stream) : "",
    news.articles?.length ? suggest.news : "",
    ...modules.map((module) => module.suggestion(snapshot, t)),
  ].filter((line) => line !== "" && line !== undefined);
  return [...own, ...text.examples].slice(0, most);
}
