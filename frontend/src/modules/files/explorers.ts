import type { ModuleId } from "../../types";
import type { Kind, PlaceId, Sort, SortName } from "./types";

/** A group of cards of the first screen. */
export type GroupName = "photos" | "favourites" | "drives" | "places" | "phones";

/** What makes an application of the explorer. They all browse the same way, and share their favourites. */
export interface Explorer {
  id: Extract<ModuleId, "files" | "videos" | "photos">;
  hue: number;
  /** The first screen, in order. */
  groups: GroupName[];
  places: PlaceId[];
  /** The only kind that shows, besides the folders. Pictures show as a grid. */
  only?: Kind;
  /** The first order, then those that can be chosen. */
  sort: Sort;
  sorts: readonly SortName[];
}

export const explorers: Record<Explorer["id"], Explorer> = {
  files: {
    id: "files",
    hue: 135,
    groups: ["favourites", "drives", "places", "phones"],
    places: ["videos", "pictures", "music", "downloads", "documents", "desktop"],
    sort: { by: "name", reversed: false },
    sorts: ["name", "date", "size", "kind"],
  },
  videos: {
    id: "videos",
    hue: 5,
    groups: ["favourites", "places", "drives"],
    places: ["videos", "downloads", "desktop"],
    only: "video",
    sort: { by: "name", reversed: false },
    sorts: ["name", "date", "size"],
  },
  photos: {
    id: "photos",
    hue: 60,
    groups: ["photos", "favourites", "places", "drives"],
    places: ["pictures", "downloads", "desktop"],
    only: "picture",
    // As they were taken.
    sort: { by: "date", reversed: true },
    sorts: ["name", "date", "size"],
  },
};
