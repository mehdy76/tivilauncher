declare module "../../types" {
  interface Modules {
    photos: { state: PhotosSnapshot; screens: never };
  }
}

/** Mirrors photos.State: the folders chosen on the PC, for the screensaver. */
export interface PhotosSnapshot {
  status: "unconfigured" | "scanning" | "ready" | "empty" | "unreachable";
  /** Ids of photos taken at random. */
  sample: string[] | null;
}
