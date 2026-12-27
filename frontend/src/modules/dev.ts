import type { AppSnapshot } from "../types";

/** What dev.ts of a module exports as "simulated", for the page to run without Go. */
export interface SimulatedModule {
  tile: AppSnapshot;
  /** Changed by call. */
  state: object;
  call(method: string, argument: unknown): Promise<unknown>;
}
