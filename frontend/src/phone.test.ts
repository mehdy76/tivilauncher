import { expect, test } from "vitest";
// @ts-expect-error: the page of the phone has no types, nor any build
import { clock, left, percent, release, size } from "../../internal/phone/page/format.js";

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
