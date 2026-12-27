import type { Messages } from "../../i18n";
import { buildEntry, capital } from "../../screens/build";
import { isOn } from "../../screens/discover";
import type { Entry } from "../../screens/entry.svelte";
import type { Card, Fact, FactForAssistant, KeyboardView, Level, ListView, Snapshot } from "../../types";
import type { WeatherTexts } from "./fr";
import type { ShownName } from "./shown";
import { weatherTextsFor } from "./texts";
import type { DayForecast, Forecast, HourForecast, HourView, Place, Sky, WeatherGlance, WeatherView } from "./types";

/** When its tile is hidden. */
export const hue = 235;

const hoursShown = 12;
const daysShown = 7;

type Value = number | null | undefined;

/** Writes a number, or nothing when it is unknown. */
const write = (value: Value, words: (value: number) => string): string => (value == null ? "" : words(value));
const degrees = (value: Value): string => write(value, (n) => `${Math.round(n) || 0}°`); // no "-0°"
const percent = (value: Value): string => write(value, (n) => `${Math.round(n)} %`);
const whole = (value: Value): string => write(value, (n) => String(Math.round(n) || 0));
/** "2026-12-26T16:30" is a time of the clocks there: no conversion. */
const clock = (time: string): string => time.slice(11, 16);
const between = (from: string, to: string, by: string): string => (from && to ? from + by + to : "");
const known = ({ value }: Fact): boolean => value !== "";

/** What time it is there, written like the times of the forecast. */
const thereNow = (forecast: Forecast, now: Date): string =>
  new Date(now.getTime() + forecast.utcOffset * 1000).toISOString().slice(0, 16);

/** Where a number falls on a scale, given where its levels end. */
const levelIn = (ends: number[], value: Value): Level | undefined => {
  if (value == null) return undefined;
  const index = ends.findIndex((end) => value < end);
  return (index < 0 ? ends.length : index) as Level;
};
/** Of the World Health Organization, whose index is a whole number. */
const uvLevel = (uv: Value) => levelIn([1, 3, 6, 8, 11], uv == null ? uv : Math.round(uv));
/** Of the European Environment Agency. */
const airLevel = (aqi: Value) => levelIn([20, 40, 60, 80, 100], aqi);

export function skyOf({ weather }: Snapshot): Sky | undefined {
  if (!weather.place || !weather.forecast) return undefined;
  const { condition, day, temperature } = weather.forecast.current;
  return { condition, day, temperature: degrees(temperature) };
}

/** Old data may start with days that are over. */
const daysFrom = (forecast: Forecast, there: string): DayForecast[] =>
  forecast.daily.filter(({ date }) => date >= there.slice(0, 10)).slice(0, daysShown);

const wordsOf = (condition: Sky["condition"], t: Messages): string => {
  const { conditions } = weatherTextsFor(t);
  return conditions[condition] ?? conditions.unknown;
};

/** Where the wind goes, for an arrow: it is told by where it comes from. */
const headingOf = (from: Value): number | undefined => (from == null ? undefined : (from + 180) % 360);

const windOf = ({ windSpeed, windDirection }: { windSpeed: Value; windDirection: Value }, text: WeatherTexts): string =>
  write(windSpeed, (n) => `${text.speed(Math.round(n))} ${write(windDirection, (from) => text.winds[Math.round(from / 45) % 8]!)}`.trim());

/** Today in a few words, for the home screen. */
export function glanceOf(snapshot: Snapshot, now: Date, t: Messages): WeatherGlance | undefined {
  const sky = skyOf(snapshot);
  const { forecast } = snapshot.weather;
  if (!sky || !forecast) return undefined;
  const text = weatherTextsFor(t);
  const { current } = forecast;
  const there = thereNow(forecast, now);
  const today = daysFrom(forecast, there).find(({ date }) => date === there.slice(0, 10));
  const [uv, aqi] = [uvLevel(today?.uv), airLevel(forecast.air?.aqi)];
  const on = (name: ShownName) => isOn(snapshot.ui.weatherOff, name);
  // Two by two above each other: the long ones together, for all of them to fit.
  const facts: (Fact & { id: ShownName })[] = [
    { id: "range", label: text.range, value: between(degrees(today?.min), degrees(today?.max), " / ") },
    { id: "wind", label: text.wind, value: windOf(current, text), heading: current.windSpeed == null ? undefined : headingOf(current.windDirection) },
    { id: "rain", label: text.rain, value: percent(today?.probability) },
    { id: "feels", label: text.feels, value: degrees(current.apparent) },
    { id: "uv", label: text.uv, value: whole(today?.uv), level: uv },
    { id: "air", label: text.air, value: aqi === undefined ? "" : text.airLevels[aqi]!, level: aqi },
  ];
  return { ...sky, place: on("city") ? (snapshot.weather.place?.name ?? "") : "", words: wordsOf(sky.condition, t), facts: facts.filter((fact) => known(fact) && on(fact.id)) };
}

/** What its tile says besides its name. */
export function cardOf(card: Card, snapshot: Snapshot, t: Messages): Card {
  const { place, forecast } = snapshot.weather;
  const sky = skyOf(snapshot);
  if (!place) return { ...card, action: { button: t.ok, label: weatherTextsFor(t).choose } };
  if (!sky || !forecast) return { ...card, message: place.name };
  return { ...card, message: `${place.name} : ${sky.temperature}, ${wordsOf(sky.condition, t).toLowerCase()}`, badge: sky.temperature };
}

/** For the assistant. */
export function factsOf(snapshot: Snapshot, t: Messages): FactForAssistant[] {
  const { facts } = weatherTextsFor(t);
  const sky = skyOf(snapshot);
  return [
    { label: facts.city, value: snapshot.weather.place?.name ?? "" },
    { label: facts.weather, value: sky ? `${sky.temperature}C, ${wordsOf(sky.condition, t)}` : "" },
  ];
}

export function buildWeather({ weather, apps, settings }: Snapshot, now: Date, t: Messages, chosen = 0): WeatherView {
  const text = weatherTextsFor(t);
  const { place, forecast, failed } = weather;
  const app = apps.find(({ view }) => view === "weather");
  const empty: WeatherView = {
    title: place?.name ?? app?.name ?? text.choose,
    hue: app?.hue ?? hue,
    note: settings.unsaved ? t.settings.unsaved : "",
    hours: [],
    rows: { temperature: "", rain: "", wind: "", uv: "", air: "", pollutants: "" },
    days: [],
    focused: 0,
    air: "",
    change: { button: t.ok, label: text.change },
    credit: text.credit,
  };
  const back = { button: t.back, label: t.home };
  if (!place) {
    return { ...empty, panel: { title: text.noPlace, text: text.noPlaceText, action: { button: t.ok, label: text.choose } } };
  }
  if (!forecast) {
    const panel = failed
      ? { title: text.offlineTitle, text: text.offlineText, busy: true, action: back }
      : { title: text.loading, text: "", busy: true, action: back };
    return { ...empty, panel };
  }
  const there = thereNow(forecast, now);
  const days = daysFrom(forecast, there);
  const focused = Math.max(0, Math.min(chosen, days.length - 1));
  const day = days[focused];
  const today = !day || day.date === there.slice(0, 10);
  const hours = hoursOf(forecast, there, today ? "" : day.date);
  const has = (key: "rain" | "wind" | "uv" | "air", name: string) => (hours.some((hour) => hour[key]) ? name : "");
  const updated = new Date(forecast.updated).toLocaleTimeString(t.locale, { hour: "2-digit", minute: "2-digit" });
  return {
    ...empty,
    note: failed ? text.stale(updated) : empty.note,
    focused,
    days: days.map(({ date, condition, min, max, probability }) => ({
      name: date === there.slice(0, 10) ? text.today : dayName(date, t),
      condition, min: degrees(min), max: degrees(max), rain: probability ? percent(probability) : "",
    })),
    detail: today ? nowDetail(forecast, day, t) : dayDetail(day, t),
    hours,
    rows: { temperature: text.hours, rain: has("rain", text.rain), wind: has("wind", text.wind), uv: has("uv", text.uv), air: has("air", text.air), pollutants: text.airNow },
    air: today ? airWords(forecast.air, t) : "",
  };
}

/** The next hours, or one hour in two of another day. */
function hoursOf(forecast: Forecast, there: string, date: string): HourView[] {
  const all = forecast.hourly;
  const picked = date
    ? all.flatMap((hour, i) => (hour.time.startsWith(date) && Number(hour.time.slice(11, 13)) % 2 === 0 ? [[hour, all[i + 1] ?? hour] as const] : []))
    : all.filter(({ time }) => time.slice(0, 13) >= there.slice(0, 13)).map((hour) => [hour, hour] as const);
  const shown = picked.slice(0, hoursShown);
  const temperatures = shown.flatMap(([{ temperature }]) => (temperature === null ? [] : [temperature]));
  const [low, high] = [Math.min(...temperatures), Math.max(...temperatures)];
  // Less than 4 degrees apart, a full-height curve would exaggerate.
  const span = Math.max(4, high - low);
  return shown.map(([hour, next]) => {
    // Rain in the hour that is not shown would be missed.
    const probability = highest(hour, next);
    const { time, condition, day, temperature, windSpeed, windDirection, uv, aqi } = hour;
    return {
      time: clock(time), condition, day, temperature: degrees(temperature),
      height: temperature === null ? 0.5 : (temperature - (low + high) / 2) / span + 0.5,
      rain: percent(probability), chance: (probability ?? 0) / 100,
      wind: whole(windSpeed), heading: headingOf(windDirection),
      uv: whole(uv), uvLevel: uvLevel(uv), air: whole(aqi), airLevel: airLevel(aqi),
    } satisfies HourView;
  });
}

const highest = (a: HourForecast, b: HourForecast): number | null =>
  a.probability === null && b.probability === null ? null : Math.max(a.probability ?? 0, b.probability ?? 0);

type Measures = Pick<DayForecast, "windSpeed" | "windDirection" | "gusts" | "uv" | "aqi" | "humidity" | "pressure" | "visibility" | "clouds">;

/** What is worth reading first, then the rest. */
function measuresOf(day: DayForecast | undefined, measures: Measures, feels: string, t: Messages): { facts: Fact[]; more: Fact[] } {
  const text = weatherTextsFor(t);
  const { gusts, uv, aqi, humidity, pressure, visibility, clouds } = measures;
  const number = new Intl.NumberFormat(t.locale, { maximumFractionDigits: 1 });
  const fallen = day?.snowfall ? text.snow(number.format(day.snowfall)) : day?.precipitation ? text.millimetres(number.format(day.precipitation)) : text.dry;
  const minutes = Math.round((day?.sunshine ?? 0) / 60);
  const [uvAt, airAt] = [uvLevel(uv), airLevel(aqi)];
  return {
    facts: [
      { label: text.rain, value: percent(day?.probability), note: day?.precipitation == null ? "" : fallen },
      { label: text.wind, value: windOf(measures, text), note: write(gusts, (n) => text.gusts(Math.round(n))) },
      { label: text.uv, value: whole(uv), note: uvAt === undefined ? "" : text.uvLevels[uvAt], level: uvAt },
      {
        label: text.sun,
        value: write(day?.sunshine, () => text.sunshine(Math.floor(minutes / 60), String(minutes % 60).padStart(2, "0"))),
        note: between(clock(day?.sunrise ?? ""), clock(day?.sunset ?? ""), " – "),
      },
      // Last: the end of the week has none, and the others must not move.
      { label: text.air, value: whole(aqi), note: airAt === undefined ? "" : text.airLevels[airAt], level: airAt },
    ].filter((fact) => known(fact) || fact.note),
    more: [
      { label: text.feels, value: feels },
      { label: text.humidity, value: percent(humidity) },
      { label: text.pressure, value: write(pressure, (n) => `${Math.round(n)} hPa`) },
      { label: text.visibility, value: write(visibility, (n) => `${number.format(n < 10_000 ? n / 1000 : Math.round(n / 1000))} km`) },
      { label: text.clouds, value: percent(clouds) },
    ].filter(known),
  };
}

/** The highest UV of the day matters more than the one of this minute. */
function nowDetail({ current, air }: Forecast, day: DayForecast | undefined, t: Messages): WeatherView["detail"] {
  const { condition, temperature, apparent } = current;
  return {
    condition, day: current.day, temperature: degrees(temperature), low: "", words: wordsOf(condition, t),
    ...measuresOf(day, { ...current, uv: day?.uv ?? current.uv, aqi: air?.aqi ?? null }, degrees(apparent), t),
  };
}

function dayDetail(day: DayForecast, t: Messages): WeatherView["detail"] {
  return {
    condition: day.condition, day: true, temperature: degrees(day.max), low: degrees(day.min), words: wordsOf(day.condition, t),
    ...measuresOf(day, day, between(degrees(day.apparentMin), degrees(day.apparentMax), " / "), t),
  };
}

function airWords(air: Forecast["air"], t: Messages): string {
  if (!air) return "";
  const text = weatherTextsFor(t);
  const gases = ([["PM2.5", air.pm25], ["PM10", air.pm10], ["NO₂", air.no2], ["O₃", air.ozone]] as const)
    .filter(([, value]) => value !== null)
    .map(([name, value]) => `${name} ${whole(value)}`);
  const pollens = air.pollens.slice(0, 2).map(({ kind }) => text.pollen[kind] ?? kind);
  return [
    gases.length > 0 ? `${gases.join(" · ")} µg/m³` : "",
    pollens.length > 0 ? `${text.pollens} : ${pollens.join(", ")}` : "",
  ].filter(Boolean).join("      ");
}

function dayName(date: string, t: Messages): string {
  return capital(new Date(`${date}T12:00:00Z`).toLocaleDateString(t.locale, { weekday: "long", timeZone: "UTC" }));
}

/** Tells apart the towns that share a name. */
export function buildPlaces(places: Place[], focused: number, t: Messages): ListView {
  return {
    title: weatherTextsFor(t).city.title,
    hue,
    note: "",
    rows: places.map(({ name, region, district, country }, i) => ({
      id: String(i),
      label: name,
      value: [...new Set([district, region, country])].filter((part) => part && part !== name).join(", "),
    })),
    focused,
    help: "",
    alert: false,
  };
}

export type CityState = "" | "searching" | "none" | "failed" | "short";

export function buildCity(entry: Entry | undefined, state: CityState, t: Messages): KeyboardView {
  const { city } = weatherTextsFor(t);
  const { title, placeholder, hint } = city;
  const alert = state !== "" && state !== "searching";
  return { ...buildEntry(entry, t), title, hue, placeholder, message: state ? city[state] : hint, alert };
}
