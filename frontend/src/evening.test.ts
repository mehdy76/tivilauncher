import { describe, expect, test } from "vitest";
import { Evening, isEvening, sunsetOf } from "./evening";
import type { Snapshot } from "./types";

const ui = (more: Partial<Snapshot["ui"]> = {}): Snapshot["ui"] =>
  ({ language: "fr", theme: "velvet", layout: "columns", keyboard: "azerty", evening: true, ...more });
const at = (hour: number, minute = 0, day = 27) => new Date(2026, 11, day, hour, minute);

describe("hours", () => {
  test("go over midnight", () => {
    for (const [hour, minute, evening] of [[21, 59, false], [22, 0, true], [23, 59, true], [0, 0, true], [6, 59, true], [7, 0, false], [12, 0, false]] as const) {
      expect(isEvening(ui(), at(hour, minute), ""), `${hour}:${minute}`).toBe(evening);
    }
    const night = ui({ eveningFrom: "00:00", eveningUntil: "06:00" });
    expect([23, 0, 5, 6].map((hour) => isEvening(night, at(hour), ""))).toEqual([false, true, true, false]);
  });

  test("follow the change of hour of the clocks", () => {
    // 2:00 becomes 3:00 on that night.
    expect(isEvening(ui(), new Date(2027, 2, 28, 3, 30), "")).toBe(true);
    expect(isEvening(ui(), new Date(2027, 2, 28, 7, 0), "")).toBe(false);
  });

  test("may start at sunset", () => {
    const sunset = ui({ eveningFrom: "sunset" });
    expect(isEvening(sunset, at(17, 30), "17:05")).toBe(true);
    expect(isEvening(sunset, at(16, 30), "17:05")).toBe(false);
    // Without a forecast, 22:00.
    expect(isEvening(sunset, at(21), "")).toBe(false);
    expect(isEvening(sunset, at(22), "")).toBe(true);
    const weather = { forecast: { daily: [{ date: "2026-12-27", sunset: "2026-12-27T17:05" }] } };
    expect(sunsetOf({ weather } as unknown as Snapshot, at(12))).toBe("17:05");
    expect(sunsetOf({ weather } as unknown as Snapshot, at(12, 0, 28))).toBe("");
  });
});

describe("the theme", () => {
  test("changes at its hour, once nothing happens", () => {
    const evening = new Evening();
    expect(evening.next(ui(), at(21), "", false)).toEqual({ theme: "velvet", dim: false });
    expect(evening.next(ui(), at(22), "", false)).toEqual({ theme: "velvet", dim: false });
    expect(evening.next(ui(), at(22, 1), "", true)).toEqual({ theme: "oled", dim: true });
    expect(evening.next(ui(), at(7, 0, 28), "", false)).toEqual({ theme: "oled", dim: true });
    expect(evening.next(ui(), at(7, 1, 28), "", true)).toEqual({ theme: "velvet", dim: false });
  });

  test("is there at once when it starts late, or when its settings change", () => {
    const evening = new Evening();
    expect(evening.next(ui(), at(23), "", false).theme).toBe("oled");
    expect(evening.next(ui({ eveningTheme: "cinema" }), at(23), "", false).theme).toBe("cinema");
    expect(evening.next(ui({ evening: false }), at(23), "", false)).toEqual({ theme: "velvet", dim: false });
  });

  test("chosen by hand stays until the evening is over", () => {
    const evening = new Evening();
    evening.next(ui(), at(23), "", false);
    evening.chosen();
    expect(evening.next(ui({ theme: "nordic" }), at(23), "", false)).toEqual({ theme: "nordic", dim: true });
    expect(evening.next(ui({ theme: "nordic" }), at(3, 0, 28), "", true).theme).toBe("nordic");
    expect(evening.next(ui({ theme: "nordic" }), at(8, 0, 28), "", true).theme).toBe("nordic");
    expect(evening.next(ui({ theme: "nordic" }), at(22, 0, 28), "", true).theme).toBe("oled");
  });

  test("chosen by day does not count at night", () => {
    const evening = new Evening();
    evening.next(ui(), at(12), "", false);
    evening.chosen();
    evening.next(ui(), at(12), "", false);
    expect(evening.next(ui(), at(22), "", true).theme).toBe("oled");
  });
});
