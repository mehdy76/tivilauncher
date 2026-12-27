import type { Direction } from "../layouts";
import { actionPlace, boardFor, firstKey, keyAt, moveKey, type Board, type KeyboardUse, type KeyPlace } from "./keyboard";

/** A key of the remote, of a keyboard, of a controller or a click. */
export interface Press {
  key: string;
  repeat: boolean;
}

export interface EntryOptions {
  use: KeyboardUse;
  /** Name of the arrangement of the letters. */
  keyboard: string;
  value?: string;
  /** Neither a sentence nor words: a phone must not add a capital. An address never is. */
  exact?: boolean;
  maxLength?: number;
  submit(value: string): void;
  cancel(): void;
  /** Listens to the user, when there is a microphone. */
  dictate?: () => void;
  /** Called before each change; false refuses it. */
  changing?: () => boolean;
}

/** A line of text being typed, with the remote or with a real keyboard. */
export class Entry {
  value = $state("");
  place = $state<KeyPlace>(firstKey());
  /** The next letter is a capital. */
  upper = $state(false);
  readonly board: Board;

  constructor(private readonly options: EntryOptions) {
    this.value = options.value ?? "";
    this.board = boardFor(options.keyboard, options.use, Boolean(options.dictate));
  }

  press(event: Press, direction?: Direction): void {
    if (event.key === "Escape") return this.options.cancel();
    if (direction) {
      this.place = moveKey(this.board, this.place, direction);
      return;
    }
    const key = keyAt(this.board, this.place);
    if ("character" in key) {
      if (event.repeat) return;
      this.insert(this.upper ? key.character.toLocaleUpperCase() : key.character);
      this.upper = false;
    } else if (key.action === "delete") {
      this.erase();
    } else if (event.repeat) {
      // Holding the button must not submit twice.
    } else if (key.action === "shift") {
      this.upper = !this.upper;
    } else if (key.action === "space") {
      this.insert(" ");
    } else if (key.action === "voice") {
      this.options.dictate?.();
    } else {
      this.submit();
    }
  }

  /** The buttons of a controller that the remote does not have. */
  shortcut(key: string): void {
    const has = (id: string) => this.board.actions.some((action) => action.id === id);
    if (key === "Erase") this.erase();
    else if (key === "PreviousTab" && has("shift")) this.upper = !this.upper;
    else if (key === "NextTab" && has("space")) this.insert(" ");
    else if (key === "PageUp") this.place = firstKey();
    else if (key === "PageDown") this.place = actionPlace(this.board, "done");
  }

  submit(): void {
    this.options.submit(this.options.use === "text" ? this.value.trim() : this.value);
  }

  /** To be typed as it is, letter by letter. */
  get address(): boolean {
    return this.options.use === "address" || Boolean(this.options.exact);
  }

  /** A password, which leaves neither this line nor this screen. */
  get secret(): boolean {
    return this.options.use === "secret";
  }

  /** The whole line, from a phone. */
  replace(text: string): void {
    const value = this.clean(text);
    if (value === this.value || this.options.changing?.() === false) return;
    this.value = value;
    this.place = actionPlace(this.board, "done");
  }

  /** What is said goes here rather than being an order. */
  get dictates(): boolean {
    return Boolean(this.options.dictate);
  }

  /** Whether a real keyboard's key writes something here. */
  accepts(key: string): boolean {
    if (key === "Backspace") return true;
    return this.options.use === "address" ? /^[\w.:/-]$/.test(key) : [...key].length === 1;
  }

  /** From a real keyboard, on which Enter then means "done". */
  type(key: string): void {
    if (key === "Backspace") this.erase();
    else this.insert(key);
    this.place = actionPlace(this.board, "done");
  }

  /** Text pasted or dictated. */
  write(text: string): void {
    this.insert(this.clean(text));
    this.place = actionPlace(this.board, "done");
  }

  private clean(text: string): string {
    // The spaces of a password count, but not the end of the line it was copied with.
    const line = this.secret ? text.replace(/[\r\n]+/g, "") : text.replace(/\s+/g, " ");
    const allowed = [...line].filter((character) => this.accepts(character));
    return this.cut(allowed.join(""));
  }

  private cut(text: string): string {
    return [...text].slice(0, this.options.maxLength ?? 200).join("");
  }

  private insert(text: string): void {
    if (this.options.changing?.() === false) return;
    this.value = this.cut(this.value + text);
  }

  erase(): void {
    if (this.options.changing?.() === false) return;
    this.value = [...this.value].slice(0, -1).join("");
  }
}
