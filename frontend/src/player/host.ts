import { watchPads } from "./gamepad";
import { ask, tell } from "./link";

/** The black window under the streams has the keyboard, and gives its keys away. */
export function runHost(): void {
  const press = (key: string, repeat: boolean) => tell({ from: "host", key, repeat });
  window.addEventListener("keydown", (event) => {
    if (event.key.startsWith("Arrow") || ["Enter", " ", "Escape", "Backspace"].includes(event.key)) event.preventDefault();
    press(event.key, event.repeat);
  });
  watchPads(press);
  window.addEventListener("blur", () => setTimeout(() => ask("/focus")));
}
