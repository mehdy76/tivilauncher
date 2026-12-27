declare module "../../types" {
  interface Modules {
    /** Mirrors files.State: the page asks for the rest. */
    files: { state: { phones: boolean; changes: number }; screens: never };
  }
}

/** Mirrors files.Status. */
export type Status = "ready" | "denied" | "gone" | "unplugged" | "unreachable" | "slow" | "failed";

/** What became of a change: "ready" when it was done. */
export type Outcome = Status | "protected" | "exists" | "name" | "used" | "permanent" | "full";

/** Mirrors files.Kind. */
export type Kind = "folder" | "picture" | "video" | "music" | "subtitle" | "document" | "archive" | "program" | "other";

export type DriveType = "fixed" | "removable" | "network" | "optical" | "memory";
export type PlaceId = "videos" | "pictures" | "music" | "downloads" | "documents" | "desktop";

export interface Drive {
  path: string;
  type: DriveType;
}

export interface UsualPlace {
  id: PlaceId;
  path: string;
}

/** Mirrors files.Start. */
export interface Start {
  drives: Drive[];
  places: UsualPlace[];
  /** Paths. Their drive may be away. */
  favourites: string[];
  /** Folders of photos chosen on the PC. */
  photos?: string[];
}

/** Mirrors files.Volume. */
export interface Volume {
  status: Status;
  label: string;
  total: number;
  free: number;
}

/** Mirrors files.Entry. */
export interface FileEntry {
  name: string;
  kind: Kind;
  size: number;
  /** In milliseconds since 1970, or 0. */
  modified: number;
  hidden: boolean;
  /** Its id, for one that the page can show: see photoURL. */
  picture?: string;
  /** When it was taken, in milliseconds too, if that is known already. */
  taken?: number;
}

/** Mirrors files.Listing. */
export interface Listing {
  status: Status;
  entries: FileEntry[];
  /** How many were left out. */
  hidden: number;
  cut: boolean;
}

export type SortName = "name" | "date" | "size" | "kind";

export interface Sort {
  by: SortName;
  /** The other way than the usual one: Z to A, the oldest or the smallest first. */
  reversed: boolean;
}
