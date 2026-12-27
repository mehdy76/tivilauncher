import type { Choice, DiscoverLayout, Row } from "../../screens/discover";
import { choiceBoxes, moveAmong } from "./geometry";

/** Four screens, more than anyone goes through. */
const most = 7 + 9 * 2;

const same = ({ act }: Choice): string => JSON.stringify(act);

/** One of each row in turn, the best thing first, for the first screen to have some of everything. */
export function mix(rows: Row[]): Choice[] {
  const seen = new Set<string>();
  const mixed: Choice[] = [];
  const add = (choice: Choice | undefined, row: Row): void => {
    if (!choice || seen.has(same(choice)) || mixed.length >= most) return;
    seen.add(same(choice));
    mixed.push({ ...choice, id: `${row.id}:${choice.id}`, kicker: choice.kicker ?? row.short });
  };
  const hero = rows.find(({ shape }) => shape === "hero");
  for (const choice of hero?.choices ?? []) add(choice, hero!);
  const others = rows.filter(({ shape }) => shape === "wide" || shape === "lines");
  const longest = Math.max(0, ...others.map(({ choices }) => choices.length));
  for (let i = 0; i < longest; i++) for (const row of others) add(row.choices[i], row);
  for (const row of rows) if (row.shape === "links") for (const choice of row.choices) add(choice, row);
  return upright(mixed);
}

/** Tall pictures go to the tall tiles. */
function upright(choices: Choice[]): Choice[] {
  const list = [...choices];
  const boxes = choiceBoxes(list.length, { place: "", aside: "", over: false });
  const isTall = (i: number): boolean => boxes[i]!.h > boxes[i]!.w;
  boxes.forEach((_, i) => {
    if (!isTall(i) || list[i]!.tile.poster) return;
    const from = list.findIndex(({ tile }, at) => at > 0 && !isTall(at) && tile.poster);
    if (from > 0) [list[i], list[from]] = [list[from]!, list[i]!];
  });
  return list;
}

export const mosaicDiscover: DiscoverLayout = {
  sideways: true,
  arrange: (rows) => {
    const choices = mix(rows);
    return choices.length > 0 ? [{ id: "hero", title: "", short: "", shape: "hero", choices }] : [];
  },
  move: (rows, at, direction, room) => {
    const boxes = choiceBoxes(rows[0]!.choices.length, room);
    const index = moveAmong(boxes, at.index, direction);
    if (index !== at.index) return { ...at, index };
    return direction === "up" ? "tabs" : direction === "right" ? "apps" : at;
  },
};
