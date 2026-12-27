import type { AppSnapshot } from "../types";

/** What dev.ts of a module exports as "simulated", for the page to run without Go. */
export interface SimulatedModule {
  tile: AppSnapshot;
  /** Changed by call. */
  state: object;
  /** For one that changes by itself. */
  follow?(changed: () => void): void;
  call(method: string, argument: unknown): Promise<unknown>;
}
