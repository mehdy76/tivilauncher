import { describe, expect, test } from "vitest";
import { groupFor, offers, readQuality } from "./quality";

const one = (group: string, height: number, framerate = 30) => ({ name: group, group, height, framerate });
const list = [one("auto", 0), one("720p60", 720, 60), one("720p30", 720), one("chunked", 1080, 60), one("480p30", 480), one("160p30", 160)];

describe("quality", () => {
  test("offers each number of lines once, from the best", () => {
    expect(offers(list).map(({ quality, name }) => `${quality} ${name}`)).toEqual(["auto ", "best 1080p60", "720 720p60", "480 480p", "160 160p"]);
    expect(offers(undefined)).toEqual([]);
    expect(offers([one("auto", 0)])).toEqual([]);
  });

  test("finds the nearest on a channel that has others", () => {
    expect(groupFor(list, "auto")).toBe("auto");
    expect(groupFor(list, "best")).toBe("chunked");
    expect(groupFor(list, 480)).toBe("480p30");
    expect(groupFor(list, 900)).toBe("720p60");
    expect(groupFor(list, 100)).toBe("160p30");
    expect(groupFor([one("chunked", 936, 60)], 720)).toBe("chunked");
    expect(groupFor([], 720)).toBe("auto");
  });

  test("reads what was saved", () => {
    expect(["best", 720, "720p", -1, undefined].map(readQuality)).toEqual(["best", 720, "auto", "auto", "auto"]);
  });
});
