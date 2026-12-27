import type { Category, Channel, Clip, FollowedChannel, LiveStream, Page, TwitchApi, Video } from "./api";

// Development only: a Twitch that needs no account.
// Categories "Vide" and "En panne" are empty and failing, and so are the searches
// "vide" and "panne". The rest of the live channels fails once, after 80 of them.
// Writing in the chat answers with the refusal whose name is the message.
const names = ["Domingo", "Kamet0", "Etoiles", "ZeratoR", "Un_nom_de_chaine_tres_long", "Ponce", "Antoine_Daniel", "MisterMV"];
const titles = [
  "On regarde vos jeux, venez discuter avant la grosse soirée de ce soir",
  "LEC : la finale", "Culture générale", "Mini-jeux du vendredi", "Speedrun, sans une seule erreur cette fois, promis, ou alors une toute petite",
];
const games = [
  "Just Chatting", "League of Legends", "Minecraft", "Trackmania", "The Legend of Zelda: Tears of the Kingdom", "Vide", "En panne",
  "Counter-Strike", "Chess", "Music", "PLAYERUNKNOWN’S BATTLEGROUNDS", "Dota 2", "Art",
];
const pageSize = 20;
const now = Date.now();
const hour = 3_600_000;

/** Pictures without the network. */
export function picture(seed: number, width: number, height: number): string {
  const hue = (seed * 47) % 360;
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}"><linearGradient id="g" x2="1" y2="1"><stop stop-color="hsl(${hue} 60% 55%)"/><stop offset="1" stop-color="hsl(${hue + 60} 60% 20%)"/></linearGradient><path fill="url(#g)" d="M0 0h${width}v${height}H0z"/><circle cx="${width / 2}" cy="${height / 2}" r="${height / 5}" fill="#fff4"/></svg>`;
  return `data:image/svg+xml,${encodeURIComponent(svg)}`;
}

function stream(i: number): LiveStream {
  const name = `${names[i % names.length]!}${i < names.length ? "" : i}`;
  const game = i % games.length;
  return {
    channelId: String(1000 + i), login: name.toLowerCase(), name, title: titles[i % titles.length]!,
    game: games[game]!, gameId: String(game + 1), viewers: Math.round(40_000 / (i + 1)), thumbnail: i % 9 === 8 ? "" : picture(i, 440, 248),
    language: "fr", started: now - (i % 7) * hour - 600_000, tags: ["Français"], labels: i % 4 === 1 ? ["Gambling"] : [], mature: i % 4 === 1,
  };
}

const streams = Array.from({ length: 120 }, (_, i) => stream(i));
export const simulatedFollowing: LiveStream[] = streams.slice(0, 11);

const categories: Category[] = Array.from({ length: 70 }, (_, i) => ({
  id: String(i + 1), name: games[i] ?? `${games[i % games.length]!} ${i}`, boxArt: i % 8 === 7 ? "" : picture(i + 5, 285, 380),
}));

const followed: FollowedChannel[] = Array.from({ length: 45 }, (_, i) => {
  const live = i % 3 === 0 ? streams[i]! : null;
  const name = live?.name ?? `Chaine_${i}`;
  return { id: live?.channelId ?? String(5000 + i), login: name.toLowerCase(), name, avatar: i % 5 === 4 ? "" : picture(i + 2, 300, 300), live };
});

const wait = (ms = 500) => new Promise((done) => setTimeout(done, ms));

/** Pages overlap by one item, as those of Twitch may. */
function pageOf<T>(items: T[], cursor: string): Page<T> {
  const from = Number(cursor || 0);
  const end = from + pageSize;
  return { items: items.slice(Math.max(0, from - 1), end), cursor: end < items.length ? String(end) : "", total: 0 };
}

let failedOnce = false;

export const simulatedTwitch: TwitchApi = {
  streams: async (categoryId, cursor) => {
    await wait();
    const game = categories.find(({ id }) => id === categoryId)?.name;
    if (game === "En panne") throw new Error("simulated");
    if (cursor === "80" && !failedOnce) {
      failedOnce = true;
      throw new Error("simulated");
    }
    return pageOf(game === "Vide" ? [] : categoryId ? streams.map((item) => ({ ...item, game: game ?? "", gameId: categoryId })) : streams, cursor);
  },
  categories: async (cursor) => {
    await wait();
    return pageOf(categories, cursor);
  },
  followed: async (cursor) => {
    await wait();
    return pageOf(followed, cursor);
  },
  search: async (text) => {
    await wait(800);
    if (text === "panne") throw new Error("simulated");
    if (text === "vide") return { channels: [], categories: [] };
    return {
      channels: followed.slice(0, 20).map(({ live, ...channel }) => ({ ...channel, live: Boolean(live), title: live?.title ?? "", game: live?.game ?? "" })),
      categories: categories.slice(0, 12),
    };
  },
  channel: async (login): Promise<Channel> => {
    await wait(700);
    if (login === "etoiles") throw new Error("simulated");
    const live = streams.find((item) => item.login === login) ?? null;
    const known = followed.find((item) => item.login === login);
    return {
      id: live?.channelId ?? known?.id ?? "1", login, name: live?.name ?? known?.name ?? login,
      description: "Des jeux, des amis et beaucoup de café. En direct du mardi au samedi à partir de 19 h, et parfois le dimanche quand il pleut. Les rediffusions restent ici deux semaines, et les meilleurs moments sont dans les clips.",
      avatar: picture(login.length, 300, 300), offlineImage: "", title: live?.title ?? "À demain !", game: live?.game ?? "Chess", gameId: live?.gameId ?? "9",
      mature: live?.mature ?? false, followed: Boolean(known), live,
    };
  },
  videos: async (channelId, cursor) => {
    await wait(900);
    if (channelId === "1003") throw new Error("simulated");
    const videos: Video[] = Array.from({ length: channelId === "1001" ? 0 : 50 }, (_, i) => ({
      id: `v${i}`, title: titles[i % titles.length]!, thumbnail: picture(i + 9, 440, 248), published: now - i * 26 * hour, seconds: 1800 + i * 911, views: 90_000 >> i % 17,
    }));
    return pageOf(videos, cursor);
  },
  clips: async (_, cursor) => {
    await wait(1100);
    const clips: Clip[] = Array.from({ length: 30 }, (_, i) => ({
      id: `c${i}`, title: titles[(i + 2) % titles.length]!, creator: names[i % names.length]!, thumbnail: picture(i + 20, 440, 248),
      created: now - i * 50 * hour, seconds: 12 + i, views: 200_000 >> i % 18,
    }));
    return pageOf(clips, cursor);
  },
  say: async (_, text) => {
    await wait();
    if (text === "failed") throw new Error("simulated");
    return ["sign-in", "forbidden", "slow_mode", "followers_only_mode", "subs_only_mode", "emote_only_mode", "msg_duplicate", "msg_rejected", "unknown"].includes(text) ? text : "";
  },
  play: async (kind, id) => {
    console.info("play", kind, id);
    if (id === "ponce") throw new Error("simulated");
  },
  playBeside: async (login) => console.info("play beside", login),
};
