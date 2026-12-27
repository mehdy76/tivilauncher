import { siJellyfin, siTwitch, siYoutube } from "simple-icons";

/** Path data on a 24 x 24 grid, by the name used in the configuration. */
export const icons: Record<string, string> = {
  youtube: siYoutube.path,
  jellyfin: siJellyfin.path,
  twitch: siTwitch.path,
  weather:
    "M9 2.2a1 1 0 0 1 2 0v1.3a1 1 0 0 1-2 0ZM2.2 9h1.3a1 1 0 0 1 0 2H2.2a1 1 0 0 1 0-2ZM3.6 3.6a1 1 0 0 1 1.4 0l1 1a1 1 0 0 1-1.4 1.4l-1-1a1 1 0 0 1 0-1.4ZM16.4 3.6a1 1 0 0 1 0 1.4l-1 1A1 1 0 0 1 14 4.600l1-1a1 1 0 0 1 1.400 0ZM5.500 12.600a5 5 0 0 1 9.300-4.100 6 6 0 0 0-5.600 3.700 5 5 0 0 0-3.700.400ZM8 22a4.500 4.500 0 1 1 1.900-8.600 5 5 0 0 1 9.500 1.300A3.700 3.700 0 0 1 18.500 22Z",
  news:
    "M2 4a2 2 0 0 1 2-2h13a2 2 0 0 1 2 2v15a1 1 0 0 0 2 0V7h1a1 1 0 0 1 1 1v11a3 3 0 0 1-3 3H5a3 3 0 0 1-3-3ZM5.500 5.500a.500.500 0 0 0-.500.500v4a.500.500 0 0 0 .500.500h10a.500.500 0 0 0 .500-.500V6a.500.500 0 0 0-.500-.500ZM6 13a1 1 0 0 0 0 2h3a1 1 0 0 0 0-2ZM12.500 13a1 1 0 0 0 0 2H15a1 1 0 0 0 0-2ZM6 17a1 1 0 0 0 0 2h3a1 1 0 0 0 0-2ZM12.500 17a1 1 0 0 0 0 2H15a1 1 0 0 0 0-2Z",
  assistant:
    "M10 2l1.9 5.6a4 4 0 0 0 2.5 2.5L20 12l-5.6 1.9a4 4 0 0 0-2.5 2.5L10 22l-1.9-5.6a4 4 0 0 0-2.5-2.5L0 12l5.6-1.9a4 4 0 0 0 2.5-2.5ZM20 1l.8 2.2L23 4l-2.2.8L20 7l-.8-2.2L17 4l2.2-.8Z",
};
