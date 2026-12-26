/** Sorts by identifier. Those that order does not know go last. */
export function arrange<T extends { id: string }>(list: T[], order: string[] | undefined): T[] {
  if (!order) return list;
  const rank = (id: string) => (order.includes(id) ? order.indexOf(id) : order.length);
  return list.toSorted((a, b) => rank(a.id) - rank(b.id));
}

export function moveTo<T>(list: T[], from: number, to: number): T[] {
  const next = list.toSpliced(from, 1);
  next.splice(to, 0, list[from]!);
  return next;
}

export const holdTime = 500;

/** Tells a press from a long one, which acts while still held. */
export class Hold {
  private timer: ReturnType<typeof setTimeout> | undefined;
  private tap: (() => void) | undefined;

  start(tap: () => void, long: () => void): void {
    this.cancel();
    this.tap = tap;
    this.timer = setTimeout(() => {
      this.cancel();
      long();
    }, holdTime);
  }

  release(): void {
    const { tap } = this;
    this.cancel();
    tap?.();
  }

  /** The release will mean nothing. */
  cancel(): void {
    clearTimeout(this.timer);
    this.tap = undefined;
  }
}
