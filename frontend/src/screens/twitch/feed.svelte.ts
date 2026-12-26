import type { Page } from "./api";

/** Nobody goes further with four arrows. */
export const maxItems = 300;
/** Pages in a row that bring nothing new: the list goes round in circles. */
const maxBarren = 4;

/** A list that grows page by page, and where the focus is in it. */
export class Feed<T> {
  items = $state.raw<T[]>([]);
  /** "idle" when there is more to ask for. */
  status = $state<"idle" | "loading" | "failed" | "done">("idle");
  /** Lists change by themselves: the focus stays on an entry, not on a place. */
  private place = $state.raw({ id: "", index: 0 });
  private cursor = "";
  private barren = 0;
  /** When its first page was asked for. */
  asked = 0;

  constructor(
    readonly idOf: (item: T) => string,
    private readonly fetch?: (cursor: string) => Promise<Page<T>>,
  ) {
    if (!fetch) this.status = "done";
  }

  get index(): number {
    const { id, index } = this.place;
    const found = id ? this.items.findIndex((item) => this.idOf(item) === id) : -1;
    return found >= 0 ? found : Math.max(0, Math.min(index, this.items.length - 1));
  }

  get current(): T | undefined {
    return this.items[this.index];
  }

  go(index: number): void {
    const item = this.items[index];
    if (item) this.place = { id: this.idOf(item), index };
  }

  /** Puts another list in place of this one, under the focus. */
  replace(items: T[], focused: boolean): void {
    if (focused) this.go(this.index);
    this.items = this.fresh(items, []);
  }

  async more(): Promise<void> {
    if (!this.fetch || this.status === "loading" || this.status === "done") return;
    this.status = "loading";
    this.asked ||= Date.now();
    try {
      const { items, cursor } = await this.fetch(this.cursor);
      const next = this.fresh(items ?? [], this.items);
      this.barren = next.length > this.items.length ? 0 : this.barren + 1;
      this.items = next.slice(0, maxItems);
      this.cursor = cursor;
      this.status = !cursor || next.length >= maxItems || this.barren >= maxBarren ? "done" : "idle";
    } catch {
      this.status = "failed";
    }
  }

  /** Without the items that are already there. */
  private fresh(items: T[], known: T[]): T[] {
    const ids = new Set(known.map(this.idOf));
    return [...known, ...items.filter((item) => !ids.has(this.idOf(item)) && ids.add(this.idOf(item)))];
  }
}
