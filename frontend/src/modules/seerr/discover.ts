import type { Snapshot } from "../../types";
import type { ModuleRow } from "../module";
import { nameOf, titleKey } from "./seerr";
import { seerrTextsFor } from "./texts";
import type { Idea } from "./types";

/** They may still show when the server is away: its page then says so. */
const ideasOf = ({ seerr: { status, ideas } }: Snapshot, list: "movies" | "series"): Idea[] =>
  status === "unconfigured" || status === "refused" ? [] : (ideas[list] ?? []);

const row = (list: "movies" | "series"): ModuleRow => ({
  id: `seerr-${list}`,
  before: "latest",
  shape: "wide",
  name: "Seerr",
  title: (t) => seerrTextsFor(t).discover[list],
  short: (t) => seerrTextsFor(t).discover.short[list],
  missing: ({ seerr: { address } }, t) => (address ? "" : seerrTextsFor(t).discover.missing),
  entries(snapshot, _, t) {
    const text = seerrTextsFor(t);
    return ideasOf(snapshot, list).map((idea) => ({
      tile: { id: titleKey(idea), name: nameOf(idea, text), title: "", details: idea.year ? String(idea.year) : "", image: idea.backdrop, poster: idea.poster, progress: 0 },
      // It cannot be watched yet, nor is it asked for from there.
      ok: text.discover.open,
    }));
  },
});

/** Films and series that nobody asked for yet, for Discover. */
export const ideaRows: ModuleRow[] = [row("movies"), row("series")];

/** The one that a row of Discover opens. */
export const ideaOf = ({ seerr: { ideas } }: Snapshot, key: string): Idea | undefined =>
  [...(ideas.movies ?? []), ...(ideas.series ?? [])].find((idea) => titleKey(idea) === key);
