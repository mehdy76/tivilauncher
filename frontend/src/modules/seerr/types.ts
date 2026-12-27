declare module "../../types" {
  interface Modules {
    seerr: { state: SeerrSnapshot; screens: "seerrserver" };
  }
}

/** Mirrors seerr.State. The key is never told to the page. */
export interface SeerrSnapshot {
  /** Of the server, "" until one is chosen. */
  address: string;
  /** refused: the server does not take the key any more. */
  status: "unconfigured" | "connecting" | "ready" | "refused" | "offline";
  /** For Discover: what is popular, that nobody has nor asked for. Null until read. */
  ideas: { movies: Idea[] | null; series: Idea[] | null };
}

export type Kind = "movie" | "tv";
export type SeerrList = "trending" | "movies" | "series" | "upcoming";

/** Where a title is, for the user: blocked ones cannot be requested. */
export type Availability = "none" | "pending" | "processing" | "partial" | "available" | "blocked";

/** Mirrors seerr.Title. */
export interface Title {
  kind: Kind;
  /** Of TMDB. A film and a series may share one. */
  id: number;
  title: string;
  /** 0 when unknown. */
  year: number;
  /** Whole addresses of pictures, or "". */
  poster: string;
  availability: Availability;
}

/** Mirrors seerr.Idea. */
export interface Idea extends Title {
  /** A wide picture, or "". */
  backdrop: string;
}

/** Mirrors seerr.Page. Pages start at 1. */
export interface TitlePage {
  items: Title[];
  page: number;
  pages: number;
}

/** Mirrors seerr.Season. */
export interface Season {
  number: number;
  /** As the server names it, or "". */
  name: string;
  episodes: number;
  availability: Availability;
  /** Of its 4K version, which the server follows on its own. */
  availability4k: Availability;
}

/** Mirrors seerr.Detail. */
export interface Detail extends Title {
  /** Of its 4K version, which the server follows on its own. */
  availability4k: Availability;
  overview: string;
  backdrop: string;
  /** Of a film, 0 when unknown. */
  minutes: number;
  genres: string[];
  /** Out of 10, 0 when unknown. */
  rating: number;
  /** Of a series, without the special episodes. Empty for a film. */
  seasons: Season[];
  /** Those that are not finished, the latest first. */
  requests: Request[];
  about: About;
}

/** Mirrors seerr.About. Dates are such as 2026-12-27, or empty. */
export interface About {
  released: string;
  /** Of a film, when it can be bought online. */
  digital: string;
  /** The next episode. */
  next: string;
  state: "" | "running" | "ended" | "canceled";
  votes: number;
  tagline: string;
  by: string[];
  cast: { name: string; role: string; photo: string }[];
}

/** Mirrors seerr.Ratings: those of other sites, 0 when unknown. */
export interface Ratings {
  /** Out of 100. */
  critics: number;
  audience: number;
  /** Out of 10. */
  imdb: number;
}

/** Mirrors seerr.Request. */
export interface Request {
  id: number;
  title: Title;
  state: "pending" | "approved" | "declined" | "failed" | "completed";
  /** Asked for, empty for a film. */
  seasons: number[];
  /** Name of who asked, or "". */
  by: string;
  /** RFC 3339. */
  created: string;
  /** 0 to 1, or -1 when nothing is being downloaded. */
  progress: number;
  /** Of the 4K version. */
  fourK: boolean;
  /** Whether the user of the key may withdraw it now. */
  cancellable: boolean;
}

export interface RequestPage {
  items: Request[];
  page: number;
  pages: number;
}

/** Mirrors seerr.Quality: a quality profile of Radarr or Sonarr. */
export interface Quality {
  server: number;
  profile: number;
  /** As written in Radarr or Sonarr, such as "HD-1080p". */
  name: string;
  /** Asks for the 4K version, on a server of its own. */
  fourK: boolean;
  /** The usual one of its server. */
  usual: boolean;
}

/** Why the server did not take a request, "" when it did. */
export type Refusal = "" | "quota" | "denied" | "duplicate" | "nothing" | "blocked";

/** Why a server was not kept, "" when it was. */
export type ConnectResult = "" | "address" | "offline" | "notseerr" | "key";

/**
 * What seerr answers to callModule. A call rejects when the server does not answer.
 * An empty key means the one already kept, only for the same server.
 */
export interface Calls {
  connect: { argument: { address: string; key: string }; answer: ConnectResult };
  forget: { argument: null; answer: null };
  browse: { argument: { list: SeerrList; page: number }; answer: TitlePage };
  search: { argument: { text: string; page: number }; answer: TitlePage };
  title: { argument: { kind: Kind; id: number }; answer: Detail };
  ratings: { argument: { kind: Kind; id: number }; answer: Ratings };
  requests: { argument: { page: number }; answer: RequestPage };
  /** Those of the usual server first, then those of the 4K one, if any. */
  qualities: { argument: { kind: Kind }; answer: Quality[] };
  /**
   * Seasons are ignored for a film. Without a quality, the server chooses with its own
   * rules, which may not give the usual one (for anime, for example).
   */
  request: { argument: { kind: Kind; id: number; seasons: number[]; quality: Pick<Quality, "server" | "profile" | "fourK"> | null }; answer: Refusal };
  /** false when the server refused. */
  cancel: { argument: { id: number }; answer: boolean };
}
