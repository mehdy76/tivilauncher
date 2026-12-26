import type { Messages } from "../i18n";
import type { Forecast, Place, SettingsView, Sky, Snapshot, WeatherView } from "../types";

const hoursShown = 12;
const daysShown = 7;

const degrees = (value: number): string => `${Math.round(value) || 0}°`; // no "-0°"
const percent = (value: number | null): string => (value === null ? "" : `${value} %`);
/** "2026-12-26T16:30" is a time of the clocks there: no conversion. */
const clock = (time: string): string => time.slice(11, 16);

/** What time it is there, written like the times of the forecast. */
const thereNow = (forecast: Forecast, now: Date): string =>
  new Date(now.getTime() + forecast.utcOffset * 1000).toISOString().slice(0, 16);

export function skyOf({ weather }: Snapshot): Sky | undefined {
  if (!weather.place || !weather.forecast) return undefined;
  const { condition, day, temperature } = weather.forecast.current;
  return { condition, day, temperature: degrees(temperature) };
}

export function buildWeather({ weather, apps, settings }: Snapshot, now: Date, t: Messages): WeatherView {
  const text = t.weather;
  const { place, forecast, failed } = weather;
  const app = apps.find(({ view }) => view === "weather");
  const empty: WeatherView = {
    title: place?.name ?? app?.name ?? text.choose,
    hue: app?.hue ?? 235,
    note: settings.unsaved ? t.settings.unsaved : "",
    hours: [],
    days: [],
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
  const { current } = forecast;
  // Old data may start with days and hours that are over.
  const days = forecast.daily.filter(({ date }) => date >= there.slice(0, 10)).slice(0, daysShown);
  const today = days[0];
  const facts = [
    { label: text.feels, value: current.apparent === null ? "" : degrees(current.apparent) },
    { label: text.wind, value: current.windSpeed === null ? "" : text.speed(Math.round(current.windSpeed)) },
    { label: text.humidity, value: percent(current.humidity) },
    { label: text.sunrise, value: clock(today?.sunrise ?? "") },
    { label: text.sunset, value: clock(today?.sunset ?? "") },
  ].filter(({ value }) => value);
  const updated = new Date(forecast.updated).toLocaleTimeString(t.locale, { hour: "2-digit", minute: "2-digit" });
  return {
    ...empty,
    note: failed ? text.stale(updated) : empty.note,
    now: { ...skyOf({ weather } as Snapshot)!, words: text.conditions[current.condition] ?? text.conditions.unknown, facts },
    hours: forecast.hourly
      .filter(({ time }) => time.slice(0, 13) >= there.slice(0, 13))
      .slice(0, hoursShown)
      .map(({ time, condition, day, temperature, probability }) => ({
        time: clock(time), condition, day, temperature: degrees(temperature), rain: probability ? percent(probability) : "",
      })),
    days: days.map(({ date, condition, min, max, probability }) => ({
      name: date === there.slice(0, 10) ? text.today : dayName(date, t),
      condition, min: degrees(min), max: degrees(max), rain: probability ? percent(probability) : "",
    })),
  };
}

function dayName(date: string, t: Messages): string {
  const name = new Date(`${date}T12:00:00Z`).toLocaleDateString(t.locale, { weekday: "long", timeZone: "UTC" });
  return name.charAt(0).toUpperCase() + name.slice(1);
}

/** Tells apart the towns that share a name. */
export function buildPlaces(places: Place[], focused: number, t: Messages): SettingsView {
  return {
    title: t.city.title,
    hue: 235,
    note: "",
    items: places.map(({ name, region, district, country }, i) => ({
      id: String(i),
      label: name,
      value: [...new Set([district, region, country])].filter((part) => part && part !== name).join(", "),
      choice: false,
    })),
    focused,
  };
}
