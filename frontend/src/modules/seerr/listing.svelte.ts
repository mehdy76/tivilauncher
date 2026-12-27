import { locate, type Place } from "../../layouts/grid";

/** Pages without anything new that are gone through at once: the server also counts what cannot be shown, such as people. */
const most = 5;

interface Page<Item> {
  items: Item[] | null;
  page: number;
  pages: number;
}

/** A list of the server, read page after page. An answer only ever goes to its own list. */
export class Listing<Item> {
  items = $state.raw<Item[]>([]);
  /** The next page is awaited. */
  loading = $state(false);
  /** The next page did not come. */
  failed = $state(false);
  private place = $state.raw<Place>({ id: "", index: 0 });
  private read = $state(0);
  private ended = $state(false);
  private busy = false;

  constructor(
    readonly key: (item: Item) => string,
    private readonly ask: (page: number) => Promise<Page<Item>>,
  ) {}

  get started(): boolean {
    return this.read > 0;
  }

  get focused(): number {
    return locate(this.items.map(this.key), this.place);
  }

  focus(index: number): void {
    const item = this.items[index];
    this.place = { id: item ? this.key(item) : "", index };
  }

  /** Reads until there is something more, if there is. A list that ended without anything is read again. */
  async more(): Promise<void> {
    if (this.busy) return;
    if (this.ended && this.items.length === 0) {
      this.read = 0;
      this.ended = false;
    }
    if (this.ended) return;
    const { length } = this.items;
    this.busy = this.loading = true;
    this.failed = false;
    try {
      for (let i = 0; i < most && !this.ended && this.items.length === length; i++) {
        const { items, pages } = await this.ask(this.read + 1);
        this.read++;
        this.ended = this.read >= pages;
        this.items = this.unique([...this.items, ...(items ?? [])]);
      }
    } catch {
      this.failed = true;
    }
    this.busy = this.loading = false;
  }

  /** Reads again what is shown, which stays when the server does not answer. */
  async refresh(): Promise<void> {
    if (this.busy || !this.started) return;
    this.busy = true;
    try {
      const all: Item[] = [];
      let last = 1;
      for (let page = 1; page <= Math.min(this.read, last); page++) {
        const { items, pages } = await this.ask(page);
        all.push(...(items ?? []));
        last = pages;
      }
      this.items = this.unique(all);
      this.ended = this.read >= last;
    } catch {
      // The snapshot tells that the server is away.
    }
    this.busy = false;
  }

  /** A title moves to the next page when the server adds others before it. */
  private unique(items: Item[]): Item[] {
    return [...new Map(items.map((item) => [this.key(item), item])).values()];
  }
}
