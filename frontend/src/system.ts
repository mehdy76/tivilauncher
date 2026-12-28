/**
 * The system of the PC, known here and nowhere else in the pages. The web view of Linux
 * says "X11; Linux x86_64". ?system=linux forces it, in the simulator.
 */
export type System = "windows" | "linux";

export function systemOf(userAgent: string, search = ""): System {
  const forced = new URLSearchParams(search).get("system");
  if (forced === "linux" || forced === "windows") return forced;
  return /X11;[^)]*Linux/.test(userAgent) ? "linux" : "windows";
}

let current = systemOf(globalThis.navigator?.userAgent ?? "", globalThis.location?.search);

export const onLinux = (): boolean => current === "linux";

/** For the tests. */
export const useSystem = (system: System): void => void (current = system);

/** What differs from the texts of Windows, which are the reference. */
export type Overrides<T> = {
  [K in keyof T]?: T[K] extends ((...args: never[]) => unknown) | readonly unknown[] ? T[K] : T[K] extends object ? Overrides<T[K]> : T[K];
};

function merged<T>(texts: T, more: Overrides<T>): T {
  const result: Record<string, unknown> = { ...(texts as Record<string, unknown>) };
  for (const [key, value] of Object.entries(more)) result[key] = value && typeof value === "object" && !Array.isArray(value) ? merged(result[key], value) : value;
  return result as T;
}

const made = new WeakMap<object, object>();

/** The texts of a language for this system: the same object every time. */
export function systemTexts<T extends object>(texts: T, linux: Overrides<T> | undefined): T {
  if (!onLinux() || !linux) return texts;
  let found = made.get(texts) as T | undefined;
  if (!found) made.set(texts, (found = merged(texts, linux)));
  return found;
}
