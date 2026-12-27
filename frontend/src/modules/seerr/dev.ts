import type { SimulatedModule } from "../dev";
import type { Availability, Calls, Detail, Idea, Quality, Request, SeerrSnapshot, Title } from "./types";

const query = new URLSearchParams(location.search);
// ?seerr=none, offline, refused, connecting, empty, slow, or a Refusal, which answers each request.
// The address "absent" does not answer, "autre" is not Seerr, and the key "non" is refused.
const wanted = query.get("seerr") ?? "";
const pageSize = 20;

const names = [
  "La Marée haute", "Les Ombres de Saint-Malo", "Nuit blanche à Lisbonne", "Le Dernier Phare", "Orbite", "Une saison en montagne", "Le Voleur de cartes",
  "L’Extraordinaire et véritable histoire du facteur qui traversa la France à pied pour rendre une lettre", "Contretemps", "Rouge pivoine", "Zone calme", "Les Invités",
];
const availabilities: Availability[] = ["none", "available", "none", "processing", "partial", "none", "pending", "none", "blocked", "none"];

/** Pictures without the network. */
function picture(seed: number, width: number, height: number): string {
  const tone = (seed * 53) % 360;
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}"><linearGradient id="g" x2=".4" y2="1"><stop stop-color="hsl(${tone} 55% 62%)"/><stop offset="1" stop-color="hsl(${tone + 50} 50% 18%)"/></linearGradient><path fill="url(#g)" d="M0 0h${width}v${height}H0z"/><circle cx="${width * (0.3 + (seed % 5) / 10)}" cy="${height * 0.32}" r="${width / 7}" fill="#fff8"/><path fill="#0006" d="M0 ${height}V${height * 0.7}L${width * 0.35} ${height * 0.55} ${width * 0.6} ${height * 0.75} ${width} ${height * 0.6}V${height}Z"/></svg>`;
  return `data:image/svg+xml,${encodeURIComponent(svg)}`;
}

const titles: Title[] = Array.from({ length: 64 }, (_, i) => ({
  kind: i % 3 === 1 ? "tv" : "movie", id: 100 + i, title: names[i % names.length]! + (i < names.length ? "" : ` ${Math.floor(i / names.length) + 1}`),
  year: i % 13 === 12 ? 0 : 2026 - (i % 30), poster: i % 9 === 4 ? "" : picture(i, 200, 300), availability: availabilities[i % availabilities.length]!,
}));

const request = (id: number, title: Title, state: Request["state"], more: Partial<Request> = {}): Request =>
  ({ id, title, state, seasons: title.kind === "tv" ? [1, 2] : [], by: "Paul", created: new Date().toISOString(), progress: -1, fourK: false, cancellable: state === "pending", ...more });
const qualities: Quality[] = [
  { server: 1, profile: 1, name: "Any", fourK: false, usual: false },
  { server: 1, profile: 4, name: "HD-1080p", fourK: false, usual: true },
  { server: 1, profile: 6, name: "HD - 720p/1080p", fourK: false, usual: false },
  { server: 2, profile: 5, name: "Ultra-HD", fourK: true, usual: true },
  { server: 2, profile: 7, name: "Remux 2160p, à défaut WEB", fourK: true, usual: false },
];
/** The 4K version of titles ("102") and of seasons ("102/1"). The third title has it already. */
const in4k = new Map<string, Availability>([["102", "available"], ["112", "pending"], ["107", "pending"], ["107/1", "pending"], ["107/2", "pending"]]);
const of4k = (key: string | number): Availability => in4k.get(String(key)) ?? "none";

let requests: Request[] = [
  request(1, titles[3]!, "approved", { progress: 0.42 }),
  request(2, titles[6]!, "pending"),
  request(3, titles[4]!, "approved", { seasons: [1, 2, 3, 5, 8], by: "Camille", progress: 0.07 }),
  request(4, titles[7]!, "declined"),
  request(6, titles[12]!, "pending", { fourK: true }),
  request(7, titles[7]!, "pending", { fourK: true, by: "Camille" }),
  request(5, { ...titles[0]!, id: 999, title: "", poster: "", year: 0 }, "failed", { by: "" }),
  ...titles.slice(20, 48).map((title, i) => request(10 + i, title, "completed")),
];

const overview = "Au bord d’un estuaire où la mer se retire plus loin chaque année, une géographe revient dans la maison de son enfance. Elle y trouve des cartes que personne n’a dessinées, et un frère qui prétend ne pas la connaître. Entre deux marées, il lui reste une nuit pour comprendre ce que le village a décidé d’oublier, et pour choisir ce qu’elle emportera.";

function detail(title: Title): Detail {
  const seasons = title.kind === "movie" ? [] : Array.from({ length: 12 }, (_, i) => ({
    number: i + 1, name: i === 4 ? "Le Retour" : `Saison ${i + 1}`, episodes: 6 + (i % 5),
    availability: (before.get(title.id) !== "partial" ? before.get(title.id) : i < 3 ? "available" : i === 4 ? "pending" : "none") as Availability,
  }));
  const own = requests.filter(({ state, title: { id } }) => id === title.id && (state === "pending" || state === "approved"));
  return {
    ...title, availability4k: of4k(title.id), overview: title.id % 7 === 5 ? "" : overview, backdrop: title.id % 5 === 2 ? "" : picture(title.id, 1280, 720), minutes: title.kind === "movie" ? 126 : 0,
    genres: ["Drame", "Mystère"], rating: 7.84, seasons: seasons.map((season) => ({ ...season, availability4k: of4k(`${title.id}/${season.number}`), availability: taken.has(`${title.id}/${season.number}`) ? "processing" : season.availability })), requests: own,
    about: {
      released: `${title.year || 2026}-09-15`, digital: title.kind === "movie" ? `${(title.year || 2026) + 1}-01-17` : "", next: title.kind === "tv" ? "2027-01-08" : "", state: title.kind === "tv" ? "running" : "",
      votes: 12_480, tagline: "La mer rend toujours ce qu’on lui confie.", by: ["Hélène Marchetti"],
      cast: ["Inès Delcourt", "Samuel Okafor", "Marguerite Vasseur-Lindqvist", "Théo Brandt", "Aya Morel"].map((name, i) => ({ name, role: ["Claire", "Le frère", "La mairesse", "Paul", "Lou"][i]!, photo: i === 3 ? "" : picture(i + 40, 185, 278) })),
    },
  };
}
/** Of the seasons, before anything is asked for. */
const before = new Map(titles.map(({ id, availability }) => [id, availability]));
const taken = new Set<string>();

const lists = { trending: titles, movies: titles.filter(({ kind }) => kind === "movie"), series: titles.filter(({ kind }) => kind === "tv"), upcoming: titles.slice(40) };
/** The last title of a page comes again at the start of the next one, as it does when a list moves. */
const paged = <Item>(all: Item[], page: number) =>
  ({ items: wanted === "empty" ? [] : all.slice(Math.max(0, (page - 1) * pageSize - 1), page * pageSize), page, pages: Math.ceil(all.length / pageSize) });

/** Some have no wide picture, and some have none at all. */
const ideas = (kind: Title["kind"]): Idea[] =>
  titles.filter((title) => title.kind === kind && title.availability === "none").slice(0, 20)
    .map((title, i) => ({ ...title, backdrop: i % 4 === 2 ? "" : picture(title.id, 780, 440) }));

const state: SeerrSnapshot = {
  address: wanted === "none" ? "" : "http://192.168.1.10:5055",
  // ?ideas=none
  ideas: { movies: ["none", "offline", "refused", "connecting"].includes(wanted) || query.get("ideas") === "none" ? null : ideas("movie"), series: query.get("ideas") === "none" || wanted ? null : ideas("tv") },
  status: ({ none: "unconfigured", offline: "offline", refused: "refused", connecting: "connecting" } as Record<string, SeerrSnapshot["status"]>)[wanted] ?? "ready",
};

const answers: { [Method in keyof Calls]: (argument: Calls[Method]["argument"]) => Calls[Method]["answer"] } = {
  connect: ({ address, key }) => {
    if (address.includes("absent")) return "offline";
    if (address.includes("autre")) return "notseerr";
    if (key === "non") return "key";
    [state.address, state.status] = [address.includes("://") ? address : `http://${address}`, "ready"];
    return "";
  },
  forget: () => {
    [state.address, state.status] = ["", "unconfigured"];
    return null;
  },
  browse: ({ list, page }) => paged(lists[list], page),
  search: ({ text, page }) => paged(titles.filter(({ title }) => title.toLowerCase().includes(text.toLowerCase())), page),
  title: ({ kind, id }) => {
    const title = titles.find((title) => title.kind === kind && title.id === id);
    if (!title) throw new Error("simulated");
    return detail(title);
  },
  requests: ({ page }) => {
    for (const one of requests) if (one.progress >= 0) one.progress = Math.min(1, one.progress + 0.03);
    return paged(requests, page);
  },
  qualities: () => qualities,
  // Some titles have none.
  ratings: ({ id }) => (id % 6 === 5 ? { critics: 0, audience: 0, imdb: 0 } : { critics: 83, audience: 90, imdb: 7.9 }),
  request: ({ kind, id, seasons, quality }) => {
    if (["quota", "denied", "duplicate", "nothing", "blocked"].includes(wanted)) return wanted as Calls["request"]["answer"];
    const title = titles.find((title) => title.kind === kind && title.id === id)!;
    const fourK = Boolean(quality?.fourK);
    if (fourK) {
      for (const key of [`${id}`, ...seasons.map((season) => `${id}/${season}`)]) in4k.set(key, "processing");
    } else {
      if (title.availability === "none") title.availability = "processing";
      for (const season of seasons) taken.add(`${id}/${season}`);
    }
    const left = (list: Idea[] | null) => list?.filter((idea) => idea.kind !== kind || idea.id !== id) ?? null;
    state.ideas = { movies: left(state.ideas.movies), series: left(state.ideas.series) };
    requests = [request(Date.now(), title, "approved", { seasons, by: "Admin", fourK }), ...requests];
    return "";
  },
  cancel: ({ id }) => {
    const found = requests.find((request) => request.id === id);
    requests = requests.filter((request) => request !== found);
    if (found?.fourK) in4k.delete(`${found.title.id}`);
    else if (found) found.title.availability = "none";
    return Boolean(found);
  },
};

export const simulated: SimulatedModule = {
  tile: { id: "seerr", name: "Seerr", icon: "seerr", image: "", url: "", hue: 275, status: "idle", view: "seerr", source: "", reason: "" },
  state,
  call: async (method, argument) => {
    await new Promise((done) => setTimeout(done, wanted === "slow" ? 3000 : 350));
    if (wanted === "offline" && method !== "connect" && method !== "forget") throw new Error("simulated");
    return structuredClone(answers[method as keyof Calls](argument as never));
  },
};
