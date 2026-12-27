import { siJellyfin, siTwitch, siYoutube } from "simple-icons";

/** Path data on a 24 x 24 grid, by the name used in the configuration. The modules have their own. */
export const icons: Record<string, string> = {
  youtube: siYoutube.path,
  jellyfin: siJellyfin.path,
  twitch: siTwitch.path,
  news:
    "M2 4a2 2 0 0 1 2-2h13a2 2 0 0 1 2 2v15a1 1 0 0 0 2 0V7h1a1 1 0 0 1 1 1v11a3 3 0 0 1-3 3H5a3 3 0 0 1-3-3ZM5.500 5.500a.500.500 0 0 0-.500.500v4a.500.500 0 0 0 .500.500h10a.500.500 0 0 0 .500-.500V6a.500.500 0 0 0-.500-.500ZM6 13a1 1 0 0 0 0 2h3a1 1 0 0 0 0-2ZM12.500 13a1 1 0 0 0 0 2H15a1 1 0 0 0 0-2ZM6 17a1 1 0 0 0 0 2h3a1 1 0 0 0 0-2ZM12.500 17a1 1 0 0 0 0 2H15a1 1 0 0 0 0-2Z",
  browser:
    "M12 1.500a10.500 10.500 0 1 0 0 21 10.500 10.500 0 0 0 0-21ZM11 4v6H7.200C7.600 7 9.200 4.700 11 4ZM13 4c1.800.700 3.400 3 3.800 6H13ZM7.900 5.100A12 12 0 0 0 5.200 10H4a8.500 8.500 0 0 1 3.900-4.900ZM16.100 5.100A8.500 8.500 0 0 1 20 10h-1.200a12 12 0 0 0-2.700-4.900ZM4 14h1.200a12 12 0 0 0 2.700 4.900A8.500 8.500 0 0 1 4 14ZM7.200 14H11v6c-1.800-.700-3.400-3-3.800-6ZM13 14h3.800c-.4 3-2 5.300-3.800 6ZM18.800 14H20a8.500 8.500 0 0 1-3.900 4.900 12 12 0 0 0 2.700-4.900Z",
  assistant:
    "M10 2l1.9 5.6a4 4 0 0 0 2.5 2.5L20 12l-5.6 1.9a4 4 0 0 0-2.5 2.5L10 22l-1.9-5.6a4 4 0 0 0-2.5-2.5L0 12l5.6-1.9a4 4 0 0 0 2.5-2.5ZM20 1l.8 2.2L23 4l-2.2.8L20 7l-.8-2.2L17 4l2.2-.8Z",
};
