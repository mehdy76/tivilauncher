import { expect, test } from "vitest";
import { titleOf } from "./titles";

const now = new Date(2026, 11, 27);

test.each([
  ["The.Bear.S03E01.1080p.WEB.H264-GRP", "The Bear S03E01", "1080p"],
  ["Dune.Part.Two.2024.2160p.UHD.BluRay.x265-GRP", "Dune Part Two (2024)", "4K"],
  ["The.Bear.S03.1080p.WEB-DL.DDP5.1.H.264-GRP", "The Bear S03", "1080p"],
  ["the.office.us.s02e01e02.720p.bluray.x264", "The office us S02E01-E02", "720p"],
  ["Show_Name_1x05_HDTV.avi", "Show Name S01E05", ""],
  ["Blade.Runner.2049.2017.1080p.BluRay.x264-GRP", "Blade Runner 2049 (2017)", "1080p"],
  ["1917.2019.1080p.BluRay.mkv", "1917 (2019)", "1080p"],
  ["2012.2009.720p.BluRay", "2012 (2009)", "720p"],
  ["S.W.A.T.2017.S05E03.720p.HDTV.x264", "S.W.A.T. (2017) S05E03", "720p"],
  ["[Group] Some Anime - 05 [1080p].mkv", "Some Anime - 05", "1080p"],
  ["Mr. Robot S01E01 1080p", "Mr. Robot S01E01", "1080p"],
  ["Le Jeu (2018) [1080p]", "Le Jeu (2018)", "1080p"],
  ["The.Daily.Show.2026.11.05.720p.WEB", "The Daily Show 2026-11-05", "720p"],
  ["Paris.Saison 2.VOSTFR.1080p", "Paris S02", "1080p"],
  ["ubuntu-26.04-desktop-amd64.iso", "ubuntu-26.04-desktop-amd64", ""],
  // Nothing is understood: as it is.
  ["1080p.WEB.H264-GRP", "1080p.WEB.H264-GRP", "1080p"],
  ["S01E01.mkv", "S01E01.mkv", ""],
  ["...", "...", ""],
  ["  ", "Sans nom", ""],
])("%s", (raw, title, quality) => {
  expect(titleOf(raw, "Sans nom", now)).toEqual({ title, quality });
});
