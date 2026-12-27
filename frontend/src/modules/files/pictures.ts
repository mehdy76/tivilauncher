/** Where a picture is. The simulation of "npm run dev" uses the picture itself as its id. */
export const photoURL = (id: string, size: "small" | "full"): string => (id.startsWith("data:") ? id : `/photos/${size}/${id}`);

/** Seconds of each photo in the slideshow. */
export const slideSeconds = 8;
/** The slideshow stops after this long without a key: the screensaver can then start. */
export const slideLimit = 60 * 60 * 1000;
/** How long the date and the place show over a photo. */
export const infoFor = 4000;
