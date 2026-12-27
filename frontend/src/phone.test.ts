import { expect, test } from "vitest";
// @ts-expect-error: the page of the phone has no types, nor any build
import { clock, left, percent, release, size } from "../../internal/phone/page/format.js";
// @ts-expect-error: the same
import { looked, trace } from "../../internal/phone/page/pc.js";

test("the names of downloads", () => {
  expect(release("The.Bear.S03E01.1080p.WEB-GRP").title).toBe("The Bear");
  expect(release("The.Bear.S03E01.1080p.WEB-GRP").more).toMatch(/^S3 [ÉE]1$/);
  expect(release("Glass.Harbour.S03.1080p.BluRay.x265-HARBOUR").title).toBe("Glass Harbour");
  expect(release("Blade.Runner.2049.2017.2160p.UHD.BluRay").title).toBe("Blade Runner 2049");
  expect(release("1917.2019.1080p.BluRay").title).toBe("1917");
  expect(release("ubuntu-26.04-desktop-amd64.iso").title).toBe("ubuntu-26.04-desktop-amd64.iso");
  expect(release("").title).toBe("");
});

test("numbers", () => {
  expect(percent(0.999)).toMatch(/^99/);
  expect(percent(1)).toMatch(/^100/);
  expect(clock(1284)).toBe("21:24");
  expect(clock(3723)).toBe("1:02:03");
  expect(size(999.96e6)).toMatch(/^1\s[GT]/);
  expect(left(null)).toBe("");
  expect(left(90 * 86_400)).toBe("");
});

test("the graphs of the PC on the phone", () => {
  // The newest is at the right, and what is absent is a gap.
  expect(trace([0, 50, 100], 100)).toBe("M45 100 L46 52 L47 4");
  expect(trace([10, null, 30], 100).match(/M/g)).toHaveLength(2);
  const sample = { networks: [{ id: "a", down: 1, up: 2 }], disks: [{ id: "0", read: 3, write: 4 }] };
  const first = looked(null, sample, 1000);
  const second = looked(first, sample, 3500);
  expect(second.lines.d0).toEqual([[3, 3], [4, 4]]);
  // What is gone is forgotten, and a pause starts again.
  expect(Object.keys(looked(second, { networks: [], disks: sample.disks }, 6000).lines)).toEqual(["d0"]);
  expect(looked(second, sample, 60_000).lines.na).toEqual([[1], [2]]);
});
