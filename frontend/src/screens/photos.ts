import type { Messages } from "../i18n";
import type { Album, Photo, ScreenView, Snapshot } from "../types";
import type { PhotoTexts } from "./photos.texts";

export const albumColumns = 4;
export const photoColumns = 6;
/** Seconds of each photo in the slideshow. */
export const slideSeconds = 8;
/** The slideshow stops after this long without a key: the screensaver can then start. */
export const slideLimit = 60 * 60 * 1000;

/** Where a picture is. The simulation of "npm run dev" uses the picture itself as its id. */
export const photoURL = (id: string, size: "small" | "full"): string => (id.startsWith("data:") ? id : `/photos/${size}/${id}`);

export interface PhotoTile {
  id: string;
  src: string;
  /** Of an album. */
  name?: string;
  count?: string;
}

export interface OnePhoto {
  id: string;
  src: string;
  next: string;
  date: string;
  position: string;
  playing: boolean;
  /** What the slideshow and the place are told with: only for a moment, not to mark the screen. */
  info: boolean;
  labels: { hint: string; back: string; previous: string; next: string };
}

export interface PhotosView extends ScreenView {
  /** Changes with what is listed. */
  id: string;
  columns: number;
  tiles: PhotoTile[];
  focused: number;
  one?: OnePhoto;
}

export interface PhotosState {
  albums: Album[];
  /** The open one, if any, and its photos. */
  album: Album | undefined;
  photos: Photo[];
  focused: number;
  viewing: boolean;
  playing: boolean;
  info: boolean;
}

/** "2026-12-27T21:30:00", in the time of the place where it was taken. */
function dayOf(taken: string, locale: string): string {
  const date = new Date(taken);
  return Number.isNaN(date.getTime()) ? "" : date.toLocaleDateString(locale, { day: "numeric", month: "long", year: "numeric" });
}

export function buildPhotos({ photos, apps }: Pick<Snapshot, "photos" | "apps">, state: PhotosState, t: Messages, text: PhotoTexts): PhotosView {
  const { album, focused } = state;
  const view: PhotosView = {
    id: album?.id ?? "albums",
    title: album?.name ?? text.title,
    path: album ? text.title : "",
    hue: apps.find((app) => app.view === "photos")?.hue ?? 60,
    note: !album && photos.skipped > 0 ? text.skipped(photos.skipped) : "",
    columns: album ? photoColumns : albumColumns,
    tiles: album
      ? state.photos.map(({ id }) => ({ id, src: photoURL(id, "small") }))
      : state.albums.map(({ id, name, count, cover }) => ({ id, name, count: text.count(count), src: photoURL(cover, "small") })),
    focused,
  };
  const ok = (label: string) => ({ button: t.ok, label });
  const panel =
    photos.status === "unconfigured" ? { title: text.noFolderTitle, text: text.noFolderText }
    : photos.status === "unreachable" ? { title: text.unreachableTitle, text: text.unreachableText, action: ok(text.retry) }
    : photos.status === "empty" ? { title: text.emptyTitle, text: text.emptyText, action: ok(text.retry) }
    : photos.status === "scanning" || view.tiles.length === 0 ? { title: text.scanningTitle, text: "", busy: true }
    : undefined;
  if (panel) return { ...view, tiles: [], panel };
  const photo = state.viewing ? state.photos[focused] : undefined;
  if (!photo) return view;
  const next = state.photos[(focused + 1) % state.photos.length]!;
  view.one = {
    id: photo.id,
    src: photoURL(photo.id, "full"),
    next: photoURL(next.id, "full"),
    date: dayOf(photo.taken, t.locale),
    position: `${focused + 1} / ${state.photos.length}`,
    playing: state.playing,
    info: state.info,
    labels: { hint: state.playing ? text.pause : text.play, back: text.back, previous: text.previous, next: text.next },
  };
  return view;
}
