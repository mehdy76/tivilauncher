import type { Backend } from "../backend";
import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import { moveInGrid } from "../layouts/grid";
import type { Album, Photo, Snapshot } from "../types";
import type { Press } from "./entry.svelte";
import { albumColumns, buildPhotos, photoColumns, slideLimit, slideSeconds } from "./photos";
import { photoTextsFor } from "./photos.texts";

/** How long the date and the place show over a photo. */
const infoFor = 4000;

/** Where the user is in the photos. The lists are asked for when they change. */
export class PhotosPage {
  private albums = $state.raw<Album[]>([]);
  private album = $state.raw<Album>();
  private photos = $state.raw<Photo[]>([]);
  /** Among the albums, or among the photos of the open one. */
  private focused = $state(0);
  /** The album that had the focus, to come back to it. */
  private from = 0;
  private viewing = $state(false);
  playing = $state(false);
  private info = $state(false);
  private infoTimer: ReturnType<typeof setTimeout> | undefined;
  private pressed = 0;
  private asked = 0;

  constructor(private readonly context: { backend: Backend; snapshot: () => Snapshot }) {}

  view(t: Messages) {
    const state = {
      albums: this.albums, album: this.album, photos: this.photos, focused: this.focused,
      viewing: this.viewing, playing: this.playing, info: this.info,
    };
    return buildPhotos(this.context.snapshot(), state, t, photoTextsFor(this.context.snapshot().ui.language));
  }

  /** Asks for the lists again, and keeps the focus on the same album or photo. */
  async load(): Promise<void> {
    const { backend } = this.context;
    const ask = ++this.asked;
    const albums = (await backend.photoAlbums()) ?? [];
    const open = this.album && albums.find(({ id }) => id === this.album!.id);
    const photos = open ? ((await backend.photoList(open.id)) ?? []) : [];
    if (ask !== this.asked) return; // another one followed
    const at = (list: { id: string }[], id: string | undefined, index: number) => {
      const found = list.findIndex((item) => item.id === id);
      return found >= 0 ? found : Math.max(0, Math.min(index, list.length - 1));
    };
    if (open) {
      this.focused = at(photos, this.photos[this.focused]?.id, this.focused);
    } else {
      this.focused = at(albums, this.album?.id ?? this.albums[this.focused]?.id, this.album ? this.from : this.focused);
      this.viewing = this.playing = false;
    }
    [this.albums, this.album, this.photos] = [albums, open, photos];
  }

  /** Back at the albums, for the next visit. */
  reset(): void {
    this.asked++;
    [this.album, this.photos] = [undefined, []];
    this.focused = this.from = 0;
    this.viewing = this.playing = false;
  }

  pause(): void {
    this.playing = false;
  }

  /** While it plays: shows the next photo after a while. Returns what stops it. */
  run(): () => void {
    const from = this.focused; // read here, for each photo to have its own wait
    const timer = setTimeout(() => {
      if (Date.now() - this.pressed >= slideLimit) this.playing = false;
      else this.focused = (from + 1) % Math.max(1, this.photos.length);
    }, slideSeconds * 1000);
    return () => clearTimeout(timer);
  }

  private tell(): void {
    this.info = true;
    clearTimeout(this.infoTimer);
    this.infoTimer = setTimeout(() => (this.info = false), infoFor);
  }

  press(event: Press, direction?: Direction): void {
    const { backend, snapshot } = this.context;
    const { status } = snapshot().photos;
    this.pressed = Date.now();
    const count = this.album ? this.photos.length : this.albums.length;
    const ready = status === "ready" && count > 0;
    if (event.key === "Escape") {
      if (!event.repeat) this.back();
    } else if (!ready) {
      if (!direction && !event.repeat && (status === "unreachable" || status === "empty")) void backend.refreshPhotos();
    } else if (this.viewing) {
      this.tell();
      if (direction === "left" || direction === "right") {
        this.focused = (this.focused + (direction === "left" ? count - 1 : 1)) % count;
      } else if (!direction && !event.repeat) {
        this.playing = !this.playing;
      }
    } else if (direction) {
      this.focused = moveInGrid(this.focused, count, this.album ? photoColumns : albumColumns, direction);
    } else if (!event.repeat) {
      if (this.album) {
        this.viewing = true;
        this.tell();
      } else {
        void this.open();
      }
    }
  }

  private async open(): Promise<void> {
    const album = this.albums[this.focused];
    if (!album) return;
    const ask = ++this.asked;
    const photos = (await this.context.backend.photoList(album.id)) ?? [];
    if (ask !== this.asked || photos.length === 0) return;
    this.from = this.focused;
    [this.album, this.photos, this.focused] = [album, photos, 0];
  }

  private back(): void {
    if (this.viewing) {
      this.viewing = this.playing = false;
    } else if (this.album && this.context.snapshot().photos.status === "ready") {
      this.asked++;
      [this.album, this.photos, this.focused] = [undefined, [], this.from];
    } else {
      this.reset();
      void this.context.backend.closeScreen();
    }
  }

  /** The mouse. */
  point(index: number): void {
    if (!this.viewing) this.focused = index;
  }
}
