import type { SimulatedModule } from "../dev";
import type { Condition, Place, WeatherSnapshot } from "./types";

const query = new URLSearchParams(location.search);
const lyon: Place = { name: "Lyon", region: "Auvergne-Rhône-Alpes", district: "Rhône", country: "France", latitude: 45.75, longitude: 4.85, timezone: "Europe/Paris" };
const skies: Condition[] = ["partly-cloudy", "rain", "clear", "snow", "fog", "thunderstorm", "showers", "cloudy"];
const at = (hours: number) => new Date(Date.now() + hours * 3_600_000).toISOString();

// ?weather=none, loading or failed, ?noair
const wantedWeather = query.get("weather") ?? "";
const state: WeatherSnapshot = {
  place: wantedWeather === "none" ? null : lyon,
  failed: wantedWeather === "failed",
  forecast: ["none", "loading"].includes(wantedWeather) ? null : {
    updated: at(0),
    utcOffset: 0,
    current: { condition: "partly-cloudy", day: true, temperature: 7.4, apparent: 4.6, humidity: 81, windSpeed: 14.2,
      windDirection: 225, gusts: 31.6, precipitation: 0, pressure: 1016.4, clouds: 62, dewPoint: 4.1, visibility: 24140, uv: 1.2 },
    hourly: Array.from({ length: 168 }, (_, i) => {
      const time = `${at(i).slice(0, 13)}:00`;
      const sun = Math.max(0, Math.sin(((Number(time.slice(11, 13)) - 7) / 12) * Math.PI));
      const wet = Math.max(0, Math.sin(i / 5));
      return {
        time, condition: skies[Math.floor(i / 3) % 8]!, day: sun > 0, temperature: 2 + sun * 8 + i / 40, apparent: sun * 8,
        precipitation: wet * 1.8, probability: Math.round(wet * 95), windSpeed: 12 + 9 * Math.sin(i / 9), windDirection: (i * 9) % 360,
        gusts: 25 + 20 * Math.sin(i / 9), uv: sun * (1 + i / 18), aqi: i < 96 ? 25 + 20 * Math.sin(i / 7) + i / 3 : null,
      };
    }),
    daily: Array.from({ length: 7 }, (_, i) => ({
      date: at(i * 24).slice(0, 10), condition: skies[i]!, min: i - 4, max: i + 6, probability: i * 12,
      apparentMin: i - 7, apparentMax: i + 3, precipitation: i * 1.3, snowfall: i === 3 ? 4.2 : 0, windSpeed: 12 + i * 7, windDirection: i * 50, gusts: 28 + i * 11,
      uv: 0.6 + i * 1.7, aqi: i < 5 ? 18 + i * 22 : null, humidity: 70 + i * 3, pressure: 1016 - i * 3, visibility: 24000 - i * 3500, clouds: i * 15, sunshine: 17000 - i * 2600,
      sunrise: `${at(i * 24).slice(0, 10)}T08:21`, sunset: `${at(i * 24).slice(0, 10)}T17:02`,
    })),
    air: query.has("noair") ? null : { aqi: 34, pm25: 11.8, pm10: 18.2, no2: 21.4, ozone: 47.9, pollens: [{ kind: "alder", level: 12 }] },
  },
};

export const simulated: SimulatedModule = {
  tile: { id: "weather", name: "Météo", icon: "weather", image: "", url: "", hue: 235, status: "idle", view: "weather", source: "", reason: "" },
  state,
  call: async (method, argument) => {
    if (method === "choose") return void (state.place = argument as Place);
    await new Promise((done) => setTimeout(done, 600));
    return argument === "xx" ? null : [lyon, { ...lyon, region: "Normandie", district: "Eure", name: "Lyons-la-Forêt" }];
  },
};
