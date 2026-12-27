// The evening mode: between two hours, a darker theme and less light. It covers
// the page only: an application has a picture of its own.
import type { Snapshot } from "./types";

type UI = Snapshot["ui"];

/** What can be chosen, the default first. "sunset" is that of the weather. */
export const eveningStarts = ["22:00", "sunset", "20:00", "21:00", "23:00", "00:00"];
export const eveningEnds = ["07:00", "05:00", "06:00", "08:00", "09:00"];

export const startOf = (ui: UI): string => ui.eveningFrom || eveningStarts[0]!;
export const endOf = (ui: UI): string => ui.eveningUntil || eveningEnds[0]!;
export const eveningThemeOf = (ui: UI): string => ui.eveningTheme || "oled";

const minutesOf = (hour: string): number => Number(hour.slice(0, 2)) * 60 + Number(hour.slice(3, 5));

/** Today's sunset, as the clocks there say it, "" when unknown. */
export function sunsetOf({ weather }: Snapshot, now: Date): string {
  const two = (n: number) => String(n).padStart(2, "0");
  const today = `${now.getFullYear()}-${two(now.getMonth() + 1)}-${two(now.getDate())}`;
  return weather.forecast?.daily?.find(({ date }) => date === today)?.sunset.slice(11, 16) ?? "";
}

/** Whether the clock is between the two hours, over midnight or not. */
export function isEvening(ui: UI, now: Date, sunset: string): boolean {
  let from = startOf(ui);
  // Without a forecast, the usual hour.
  if (from === "sunset") from = sunset || eveningStarts[0]!;
  const [start, end] = [minutesOf(from), minutesOf(endOf(ui))];
  const at = now.getHours() * 60 + now.getMinutes();
  return start > end ? at >= start || at < end : at >= start && at < end;
}

/** Follows the clock, without changing the colours under somebody's eyes. */
export class Evening {
  private on = false;
  private settings = "";
  /** A theme chosen during the evening is kept until it is over. */
  private byHand = false;

  /** The user chose a theme themselves. */
  chosen(): void {
    this.byHand = true;
  }

  /** quiet: nothing is happening, the page may change by itself. */
  next(ui: UI, now: Date, sunset: string, quiet: boolean): { theme: string; dim: boolean } {
    const due = Boolean(ui.evening) && isEvening(ui, now, sunset);
    const settings = [ui.evening, ui.eveningFrom, ui.eveningUntil, ui.eveningTheme].join();
    if (settings !== this.settings) {
      // Just changed by the user, who looks for the effect.
      this.settings = settings;
      this.byHand = false;
      this.on = due;
    } else if (quiet) this.on = due;
    if (!due && !this.on) this.byHand = false;
    return { theme: this.on && !this.byHand ? eveningThemeOf(ui) : ui.theme, dim: this.on };
  }
}
