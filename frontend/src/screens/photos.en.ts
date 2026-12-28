import type { Overrides } from "../system";
import type { PhotoTexts } from "./photos.fr";

export const linux: Overrides<PhotoTexts> = {
  noFolderText: "On the PC, open “Configurer TiviLauncher”, then add your folders under “Photos”.",
};

const en: PhotoTexts = {
  title: "Photos",
  count: (n) => (n > 1 ? `${n} photos` : `${n} photo`),
  skipped: (n) => (n > 1 ? `${n} HEIC photos not shown` : `${n} HEIC photo not shown`),
  noFolderTitle: "No folder of photos",
  noFolderText: "On the PC, open “Configurer TiviLauncher” in the Start menu, then add your folders under “Photos”.",
  scanningTitle: "Reading the folders…",
  unreachableTitle: "The folders do not answer",
  unreachableText: "Check that the drive is plugged in, or that the device on the network is on.",
  emptyTitle: "No photos",
  emptyText: "The chosen folders hold no JPEG, PNG or WebP file.",
  retry: "Try again",
  play: "Slideshow",
  pause: "Pause",
  back: "Back",
  previous: "Previous photo",
  next: "Next photo",
};

export default en;
