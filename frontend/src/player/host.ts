import { watchPads } from "./gamepad";
import { ask, post, tell } from "./link";

/** Tells whether the keys come from the remote or from a keyboard: see keys.go in
    cmd/tivilauncher-twitch. */
async function followKeys(): Promise<never> {
  let known = "";
  for (;;) {
    try {
      const response = await post(`/keys?known=${known}`);
      if (response.status === 200) tell({ from: "keys", device: (known = (await response.json()) as string) });
      else if (!response.ok) throw new Error(response.statusText);
    } catch {
      await new Promise((resolve) => setTimeout(resolve, 1000));
    }
  }
}

/** The black window under the streams has the keyboard, and gives its keys away. */
export function runHost(): void {
  window.addEventListener("keydown", (event) => {
    if (event.key.startsWith("Arrow") || ["Enter", " ", "Escape", "Backspace"].includes(event.key)) event.preventDefault();
    tell({ from: "host", key: event.key, repeat: event.repeat });
  });
  watchPads((key, repeat) => tell({ from: "host", key, repeat, pad: true }));
  void followKeys();
  window.addEventListener("blur", () => setTimeout(() => ask("/focus")));
}
