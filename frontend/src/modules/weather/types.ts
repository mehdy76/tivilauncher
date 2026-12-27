import type { Fact, Hint, Level, ScreenView } from "../../types";

declare module "../../types" {
  interface Modules {
    weather: { state: WeatherSnapshot; screens: "city" };
  }
}

/** Mirrors weather.State. */
export interface WeatherSnapshot {
  place: Place | null;
  forecast: Forecast | null;
  failed: boolean;
}

export interface Place {
  name: string;
  region: string;
  district: string;
  country: string;
  latitude: number;
  longitude: number;
  timezone: string;
}

export type Condition =
  | "unknown" | "clear" | "partly-cloudy" | "cloudy" | "fog" | "drizzle" | "rain"
  | "freezing-rain" | "snow" | "showers" | "snow-showers" | "thunderstorm";

/** Times are those of the clocks there: they are cut, never converted. */
export interface Forecast {
  updated: string;
  /** Seconds. */
  utcOffset: number;
  current: {
    condition: Condition;
    day: boolean;
    temperature: number;
    apparent: number | null;
    humidity: number | null;
    windSpeed: number | null;
    /** Where it comes from, in degrees. */
    windDirection: number | null;
    gusts: number | null;
    precipitation: number | null;
    pressure: number | null;
    clouds: number | null;
    dewPoint: number | null;
    /** Metres. */
    visibility: number | null;
    uv: number | null;
  };
  /** From the current hour to the end of the last day. */
  hourly: HourForecast[];
  daily: DayForecast[];
  /** What the air holds now. Null when unknown. */
  air: {
    /** European index, 0 for the best. */
    aqi: number | null;
    /** µg/m³, like the next ones. */
    pm25: number | null;
    pm10: number | null;
    no2: number | null;
    ozone: number | null;
    /** In grains per m³, the highest first. */
    pollens: { kind: Pollen; level: number }[];
  } | null;
}

export type Pollen = "alder" | "birch" | "grass" | "mugwort" | "olive" | "ragweed";

export interface HourForecast {
  time: string;
  condition: Condition;
  day: boolean;
  temperature: number | null;
  apparent: number | null;
  precipitation: number | null;
  probability: number | null;
  windSpeed: number | null;
  windDirection: number | null;
  gusts: number | null;
  uv: number | null;
  aqi: number | null;
}

export interface DayForecast {
  date: string;
  condition: Condition;
  min: number | null;
  max: number | null;
  apparentMin: number | null;
  apparentMax: number | null;
  probability: number | null;
  /** Millimetres. */
  precipitation: number | null;
  /** Centimetres. */
  snowfall: number | null;
  windSpeed: number | null;
  windDirection: number | null;
  gusts: number | null;
  uv: number | null;
  aqi: number | null;
  humidity: number | null;
  pressure: number | null;
  visibility: number | null;
  clouds: number | null;
  sunrise: string;
  sunset: string;
  /** Seconds. */
  sunshine: number | null;
}

/** The weather in a glance. */
export interface Sky {
  condition: Condition;
  day: boolean;
  temperature: string;
}

/** Today in a few words. */
export interface WeatherGlance extends Sky {
  /** Empty when it is not wanted. */
  place: string;
  words: string;
  facts: Fact[];
}

export interface HourView extends Sky {
  time: string;
  /** Height on the curve, 0 to 1. */
  height: number;
  rain: string;
  /** 0 to 1. */
  chance: number;
  wind: string;
  /** Where the wind goes, in degrees. */
  heading?: number;
  uv: string;
  uvLevel?: Level;
  air: string;
  airLevel?: Level;
}

export interface WeatherView extends ScreenView {
  days: { name: string; condition: Condition; min: string; max: string; rain: string }[];
  focused: number;
  /** Of the focused day: now, for today. */
  detail?: { condition: Condition; day: boolean; temperature: string; low: string; words: string; facts: Fact[]; more: Fact[] };
  hours: HourView[];
  /** Names of the rows of the hours, empty for one that has nothing to show. */
  rows: { temperature: string; rain: string; wind: string; uv: string; air: string; pollutants: string };
  /** What the air holds now. */
  air: string;
  change: Hint;
  credit: string;
}
