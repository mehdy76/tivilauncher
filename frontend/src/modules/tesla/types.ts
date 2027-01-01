import type { Question, ScreenView } from "../../types";

declare module "../../types" {
  interface Modules {
    tesla: { state: TeslaSnapshot; screens: "teslasetup" };
  }
}

/** Mirrors tesla.State. Nothing in it gives access to the car. */
export interface TeslaSnapshot {
  domain: string;
  client: boolean;
  secret: boolean;
  key: boolean;
  /** The sign-in waits in the browser of the PC. */
  signing: boolean;
  signedIn: boolean;
  problem: Problem | "";
  /** Their names. */
  cars: string[];
  chosen: number;
  /** What it last told. */
  car: Car | null;
  asleep: boolean;
  busy: "" | "waking" | "sending" | "reading";
}

/** Mirrors the reasons of client.go. */
export type Problem =
  | "invalid" | "missing" | "keyfile" | "client" | "domain" | "signin" | "unpaired" | "asleep" | "offline" | "limit" | "failed" | "nocar";

/** Mirrors tesla.Car. Temperatures are in °C. */
export interface Car {
  at: string;
  /** Percent. */
  battery: number;
  limit: number;
  /** Miles, whatever the car shows. */
  range: number;
  miles: boolean;
  charging: string;
  minutes: number;
  inside: number | null;
  outside: number | null;
  climate: boolean;
  target: number;
  min: number;
  max: number;
  /** From 0 to 3. */
  driver: number;
  passenger: number;
  rear: number;
}

export type Seat = "driver" | "passenger" | "rear";

/** What to change in the car. What is absent stays as it is. */
export type Order = Partial<Pick<Car, "climate" | "target" | Seat>>;

export type CarRow = "climate" | "target" | Seat | "refresh";

export interface CarView extends ScreenView {
  battery: { value: string; percent: number; low: boolean; charging: boolean; words: string; range: string } | undefined;
  facts: { label: string; value: string }[];
  /** When it told all this. */
  told: string;
  rows: { id: CarRow; label: string; value: string; on?: boolean; /** Out of three. */ level?: number; /** Left and right change it. */ turns?: boolean }[];
  focused: number;
  help: string;
  alert: boolean;
  asks?: Question;
}
