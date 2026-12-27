/**
 * A controller for the simulators, with "?pad" in their address. The keyboard stands for
 * it: arrows, Enter (A), Escape (B), Backspace (X), F8 (Y), Home and End (LB and RB),
 * PageUp and PageDown (LT and RT), and the arrows with Shift (the right stick). F2 goes
 * from the controller to the remote and back: the keys are then those of the remote.
 * Without it, the keys are those of the remote, or of a keyboard with "?device=keyboard";
 * "?device=mouse" shows the hints of the mouse, which also come when it is used.
 */
import type { Press } from "../screens/entry.svelte";

const buttons: Record<string, string> = {
  ArrowUp: "ArrowUp", ArrowDown: "ArrowDown", ArrowLeft: "ArrowLeft", ArrowRight: "ArrowRight",
  Enter: "Enter", Escape: "Escape", Backspace: "Erase", F8: "Voice",
  Home: "PreviousTab", End: "NextTab", PageUp: "PageUp", PageDown: "PageDown",
};
/** Those that Go repeats. */
const repeats = /^(Arrow|Scroll|Page|Erase)/;

export const padAsked = (): boolean => new URLSearchParams(location.search).has("pad");

export const deviceAsked = (): string => (padAsked() ? "pad" : (new URLSearchParams(location.search).get("device") ?? "remote"));

/** Gives what the buttons send, before the page sees the keys. More changes what some keys stand for. */
export function simulatePad(listener: (press: Press & { up: boolean }) => void, more: Record<string, string> = {}): void {
  if (!padAsked()) return;
  let on = true;
  const give = (event: KeyboardEvent, up: boolean) => {
    if (event.key === "F2") {
      if (!up) on = !on;
    } else {
      let key = on ? { ...buttons, ...more }[event.key] : undefined;
      if (!key) return;
      if (event.shiftKey) key = key.replace("Arrow", "Scroll");
      if (up ? key === "Enter" : !event.repeat || repeats.test(key)) listener({ key, repeat: event.repeat, up });
    }
    event.preventDefault();
    event.stopImmediatePropagation();
  };
  addEventListener("keydown", (event) => give(event, false), { capture: true });
  addEventListener("keyup", (event) => give(event, true), { capture: true });
}
