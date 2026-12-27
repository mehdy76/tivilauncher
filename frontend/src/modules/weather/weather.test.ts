import { describe, expect, test } from "vitest";
import { languages } from "../../i18n";
import fr from "../../i18n/fr";
import type { Snapshot } from "../../types";
import { weatherTextsFor } from "./texts";
import type { DayForecast, Forecast, HourForecast } from "./types";
import { buildWeather, glanceOf } from "./weather";

const texts = weatherTextsFor(fr);
const now = new Date("2026-12-26T21:10:00Z"); // 22:10 there
const pad = (n: number) => String(n).padStart(2, "0");

const hour = (i: number): HourForecast => ({
  time: `2026-12-${pad(26 + Math.floor((22 + i) / 24))}T${pad((22 + i) % 24)}:00`,
  condition: "rain", day: false, temperature: i, apparent: i, precipitation: 0, probability: i % 2 ? 80 : 10,
  windSpeed: 12.4, windDirection: 270, gusts: 30, uv: 0, aqi: i < 48 ? 45 : null,
});
const day = (i: number): DayForecast => ({
  date: `2026-12-${26 + i}`, condition: "snow", min: -0.4, max: 5.6, apparentMin: -3, apparentMax: 2, probability: 60,
  precipitation: 2.44, snowfall: i === 2 ? 1.5 : 0, windSpeed: 40, windDirection: 350, gusts: 70, uv: 5.6, aqi: i < 5 ? 101 : null,
  humidity: 80, pressure: 1003.6, visibility: 4200, clouds: 90, sunrise: `2026-12-${26 + i}T08:21`, sunset: `2026-12-${26 + i}T17:02`, sunshine: 11_100,
});
const forecast = (): Forecast => ({
  updated: now.toISOString(),
  utcOffset: 3600,
  current: {
    condition: "clear", day: false, temperature: -0.2, apparent: -4.6, humidity: 81, windSpeed: 14.2, windDirection: 225, gusts: 31.6,
    precipitation: 0, pressure: 1016.4, clouds: 0, dewPoint: -3, visibility: 24_140, uv: 0,
  },
  hourly: Array.from({ length: 168 }, (_, i) => hour(i)),
  daily: Array.from({ length: 7 }, (_, i) => day(i)),
  air: { aqi: 34, pm25: 11.8, pm10: null, no2: 21, ozone: 48, pollens: [{ kind: "birch", level: 12 }] },
});
const snapshot = (change: Partial<Forecast> = {}): Snapshot =>
  ({ ui: {}, weather: { place: { name: "Lyon" }, forecast: { ...forecast(), ...change }, failed: false }, apps: [], settings: { unsaved: false } }) as unknown as Snapshot;
const find = (facts: { label: string }[] | undefined, label: string) => facts?.find((fact) => fact.label === label);

describe("home screen", () => {
  test("tells today without opening anything", () => {
    const glance = glanceOf(snapshot(), now, fr)!;
    expect(glance).toMatchObject({ temperature: "0°", words: "Ciel dégagé" });
    expect(glance.facts.map(({ value }) => value)).toEqual(["0° / 6°", "14 km/h SO", "60 %", "-5°", "6", "Correct"]);
    expect(glance.facts[4]!.level).toBe(3);
    // From the south-west, so towards the north-east.
    expect(glance).toMatchObject({ place: "Lyon", facts: [{}, { heading: 45 }, {}, {}, {}, {}] });
  });

  test("tells only what is wanted", () => {
    const glance = glanceOf({ ...snapshot(), ui: { weatherOff: "air,city,uv,later" } } as Snapshot, now, fr)!;
    expect(glance.place).toBe("");
    expect(glance.facts.map(({ label }) => label)).toEqual([texts.range, texts.wind, texts.rain, texts.feels]);
  });

  test("leaves out what is unknown", () => {
    const facts = glanceOf(snapshot({ air: null, daily: [] }), now, fr)!.facts;
    expect(facts.map(({ label }) => label)).toEqual([texts.wind, texts.feels]);
    expect(glanceOf({ ...snapshot(), weather: { place: null, forecast: null, failed: false } }, now, fr)).toBeUndefined();
  });
});

describe("weather screen", () => {
  test("shows now and the next hours for today", () => {
    const view = buildWeather(snapshot(), now, fr);
    expect(view.days.map(({ name }) => name).slice(0, 2)).toEqual([texts.today, "Dimanche"]);
    expect(view.detail).toMatchObject({ temperature: "0°", low: "" });
    expect(find(view.detail?.facts, "Vent")).toMatchObject({ value: "14 km/h SO", note: "Rafales 32 km/h" });
    expect(find(view.detail?.facts, "Soleil")).toMatchObject({ value: "3 h 05", note: "08:21 – 17:02" });
    expect(view.hours.map(({ time }) => time).slice(0, 3)).toEqual(["22:00", "23:00", "00:00"]);
    expect(view.hours).toHaveLength(12);
    expect(view.hours[0]).toMatchObject({ rain: "10 %", wind: "12", heading: 90, airLevel: 2 });
    expect(view.air).toBe("PM2.5 12 · NO₂ 21 · O₃ 48 µg/m³      Pollens : bouleau");
  });

  test("shows the whole of another day, and no rain is missed", () => {
    const view = buildWeather(snapshot(), now, fr, 2);
    expect(view.detail).toMatchObject({ temperature: "6°", low: "0°", words: "Neige" });
    expect(find(view.detail?.facts, "Pluie")).toMatchObject({ value: "60 %", note: "1,5 cm de neige" });
    expect(find(view.detail?.facts, "Vent")).toMatchObject({ value: "40 km/h N" });
    expect(find(view.detail?.facts, "Air")).toMatchObject({ value: "101", level: 5 });
    expect(find(view.detail?.more, "Visibilité")).toMatchObject({ value: "4,2 km" });
    expect(view.hours.map(({ time }) => time)).toEqual(Array.from({ length: 12 }, (_, i) => `${pad(i * 2)}:00`));
    expect(view.hours.every(({ rain }) => rain === "80 %")).toBe(true);
    expect(view.hours.every(({ height }) => height >= 0 && height <= 1)).toBe(true);
    expect(view.air).toBe("");
  });

  test("hides what the last days do not have", () => {
    const view = buildWeather(snapshot(), now, fr, 99);
    expect(view.focused).toBe(6);
    expect(find(view.detail?.facts, "Air")).toBeUndefined();
    expect(view.rows).toMatchObject({ uv: "UV", air: "" });
  });

  test("bears missing numbers and an old forecast", () => {
    const hourly = [{ ...hour(0), temperature: null, probability: null, windSpeed: null, windDirection: null, uv: null, aqi: null }];
    const view = buildWeather(snapshot({ hourly, daily: [], air: null }), now, fr, 3);
    expect(view.hours[0]).toMatchObject({ temperature: "", rain: "", wind: "", uv: "", air: "" });
    expect(view.rows).toMatchObject({ rain: "", wind: "", uv: "", air: "" });
    expect(view.detail?.facts.every(({ value, note }) => value || note)).toBe(true);
    const later = buildWeather(snapshot(), new Date("2026-12-28T10:00:00Z"), fr);
    expect(later.days).toHaveLength(5);
    expect(later.hours[0]!.time).toBe("11:00");
  });

  test.each(Object.entries(languages))("%s names every level and wind", (_, t) => {
    const words = weatherTextsFor(t);
    expect([words.uvLevels.length, words.airLevels.length, words.winds.length]).toEqual([6, 6, 8]);
  });
});
