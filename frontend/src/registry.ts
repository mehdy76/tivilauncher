/**
 * Looks a setting up, falling back to a default: a typo in the configuration
 * must never leave the TV with a blank screen.
 */
export function pick<T>(kind: string, entries: Record<string, T>, wanted: string, fallback: string): T {
  if (Object.hasOwn(entries, wanted)) return entries[wanted]!;
  console.warn(`Unknown ${kind} "${wanted}", using "${fallback}"`);
  return entries[fallback]!;
}
