import type { Direction } from "../layouts";

/** What is typed: an address needs its signs, a sentence its accents, a page of the web all of them, a password every sign, the path of a file those that Windows allows. */
export type KeyboardUse = "address" | "text" | "web" | "secret" | "path";
export type KeyAction = "shift" | "space" | "voice" | "delete" | "done";

/** The buttons of a controller that do the same from anywhere: see Entry.shortcut. */
export const keyButtons: Record<KeyAction, string> = { shift: "LB", space: "RB", voice: "Y", delete: "X", done: "RT" };

export interface Board {
  rows: string[][];
  /** The last row: wide keys, whose spans add up to keyColumns. */
  actions: { id: KeyAction; span: number }[];
}

export interface KeyPlace {
  row: number;
  column: number;
}

export const keyColumns = 10;

/** Three rows of letters, which leave room for four signs. */
const letters: Record<string, [string, string, string]> = {
  azerty: ["azertyuiop", "qsdfghjklm", "wxcvbn"],
  qwerty: ["qwertyuiop", "asdfghjkl", "zxcvbnm"],
  abc: ["abcdefghij", "klmnopqrst", "uvwxyz"],
};
const signs: Record<KeyboardUse, string> = { address: ".-:/", text: "'-?!", web: ".-@/", secret: ".-_@", path: ".-_\\" };
const moreSigns = "_:!?'&#+=%";
/** With those above, all the signs of a keyboard. */
const secretSigns = ["!?#$%&*+=/", ":;,'\"()[]\\", "<>{}|~^`€£"];
const accents = "éèêàâçùîôû";
const more: Partial<Record<KeyboardUse, string[]>> = { web: [moreSigns, accents], secret: secretSigns, path: [":/#$%&+=!,", "()[]{}'\"~@", accents] };

/** The first one is the default. */
export const keyboardNames = Object.keys(letters);

export function boardFor(name: string, use: KeyboardUse, voice = false): Board {
  const chosen = Object.hasOwn(letters, name) ? letters[name]! : letters["azerty"]!;
  // Signs fill the short rows, for every row to have ten keys.
  const left = [...signs[use]];
  const rows = ["1234567890", ...chosen].map((row) => [...row, ...left.splice(0, keyColumns - row.length)]);
  if (use === "address") {
    return { rows, actions: [{ id: "delete", span: 5 }, { id: "done", span: 5 }] };
  }
  if (more[use]) {
    rows.push(...more[use].map((row) => [...row]));
    return { rows, actions: [{ id: "shift", span: 2 }, { id: "space", span: 3 }, { id: "delete", span: 2 }, { id: "done", span: 3 }] };
  }
  rows.push([...accents]);
  const actions: Board["actions"] = voice
    ? [{ id: "space", span: 3 }, { id: "voice", span: 2 }, { id: "delete", span: 2 }, { id: "done", span: 3 }]
    : [{ id: "space", span: 4 }, { id: "delete", span: 3 }, { id: "done", span: 3 }];
  return { rows, actions };
}

/** Where typing starts: the first letter. */
export const firstKey = (): KeyPlace => ({ row: 1, column: 0 });

function actionIndex(board: Board, column: number): number {
  let end = 0;
  const index = board.actions.findIndex(({ span }) => column < (end += span));
  return index < 0 ? board.actions.length - 1 : index;
}

/** The first column of an action. */
function actionColumn(board: Board, index: number): number {
  return board.actions.slice(0, index).reduce((sum, { span }) => sum + span, 0);
}

export function actionPlace(board: Board, id: KeyAction): KeyPlace {
  const index = board.actions.findIndex((action) => action.id === id);
  return { row: board.rows.length, column: actionColumn(board, Math.max(0, index)) };
}

export function moveKey(board: Board, { row, column }: KeyPlace, direction: Direction): KeyPlace {
  const last = board.rows.length;
  switch (direction) {
    case "up":
      return { row: Math.max(0, row - 1), column };
    case "down":
      return { row: Math.min(last, row + 1), column };
    default: {
      const by = direction === "left" ? -1 : 1;
      if (row === last) {
        const next = actionIndex(board, column) + by;
        return next < 0 || next >= board.actions.length ? { row, column } : { row, column: actionColumn(board, next) };
      }
      return { row, column: Math.max(0, Math.min(keyColumns - 1, column + by)) };
    }
  }
}

/** What OK does there: a character, or one of the actions. */
export function keyAt(board: Board, { row, column }: KeyPlace): { character: string } | { action: KeyAction } {
  const character = board.rows[row]?.[column];
  return character === undefined ? { action: board.actions[actionIndex(board, column)]!.id } : { character };
}
