import { afterEach, describe, expect, test } from "vitest";
import { posterColumns, posterPitch } from "./modules/seerr/seerr";
import { applyScale, pageHeight, pageWidth, panelRoom, scaleOf, scales } from "./scale.svelte";
import { smallColumns, streamColumns } from "./screens/twitch/pages.svelte";

afterEach(() => applyScale());

describe("the display size", () => {
  test("is the usual one until another is chosen", () => {
    expect([scaleOf(), scaleOf(0), scaleOf(95), scaleOf(120)]).toEqual([100, 100, 100, 120]);
    expect([pageWidth(), pageHeight(), panelRoom()]).toEqual([1920, 1080, 600]);
    expect([streamColumns(), smallColumns()]).toEqual([3, 6]);
    expect([posterColumns(), posterPitch()]).toEqual([6, 548]);
  });

  test.each(scales)("at %i%, the pictures of a row fit between the margins", (scale) => {
    applyScale(scale);
    expect(streamColumns() * 500).toBeLessThanOrEqual(pageWidth() - 192);
    expect(smallColumns() * 240).toBeLessThanOrEqual(pageWidth() - 192);
    expect(panelRoom()).toBeGreaterThan(400);
    // The posters of Seerr: a whole row shows, down to its words, under the line of the lists.
    expect(posterColumns() * 258).toBeLessThanOrEqual(pageWidth() - 192);
    expect(posterPitch() + 228).toBeLessThanOrEqual(pageHeight());
  });
});
