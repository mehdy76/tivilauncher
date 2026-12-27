import { describe, expect, test } from "vitest";
import { adjustText, clock, codecName, languageName, pictureText, trackTexts } from "./names";
import { defaults } from "./session.svelte";
import { wordsFor } from "./words";

const fr = wordsFor("fr-FR");
const en = wordsFor("en-US");

test.each([
  ["fre", "Français"], ["fra", "Français"], ["fr", "Français"], ["ger", "Allemand"], ["chi", "Chinois"], ["dut", "Néerlandais"],
  ["fr-CA", "Français canadien"], ["pt_BR", "Portugais brésilien"],
  ["", ""], ["und", ""], ["MUL", ""], ["not a code", ""],
])("the language %j is %j", (code, name) => {
  expect(languageName(code, "fr-FR")).toBe(name);
});

test("languages follow that of the page", () => {
  expect(languageName("ger", "en-US")).toBe("German");
});

test.each([["eac3", "Dolby Digital+"], ["dts", "DTS"], ["hdmv_pgs_subtitle", "PGS"], ["pcm_s24le", "PCM"], ["flac", "FLAC"], ["mov_text", ""]])("the codec %s is %j", (codec, name) => {
  expect(codecName(codec)).toBe(name);
});

describe("tracks", () => {
  const texts = (...tracks: Parameters<typeof trackTexts>[0]) => [...trackTexts(tracks, fr, "fr-FR").values()].map(({ name, note }) => [name, note]);

  test("say what tells them apart", () => {
    expect(texts(
      { id: 1, language: "fre", title: "VFF", codec: "eac3", channels: 6 },
      { id: 2, language: "fre", title: "français", codec: "aac", channels: 2 },
      { id: 3, language: "eng", codec: "subrip", forced: true },
      { id: 4, language: "eng", title: "movie.eng.srt", codec: "subrip", external: true },
      { id: 5, title: "Commentaire" },
      { id: 6, channels: 3 },
    )).toEqual([
      ["Français", "VFF · 5.1 · Dolby Digital+"],
      ["Français", "Stéréo · AAC"],
      ["Anglais", "Forcés · SRT"],
      ["Anglais", "Fichier à part · SRT"],
      ["Commentaire", ""],
      ["Piste 6", "3 canaux"],
    ]);
  });

  test("are numbered when they read the same", () => {
    expect(texts({ id: 1, language: "fre" }, { id: 2, language: "fre" }).map(([name]) => name)).toEqual(["Français", "Français (2)"]);
  });
});

test("the picture", () => {
  const picture = { width: 3840, height: 1608, hdr: true, codec: "hevc", hardware: true };
  expect(pictureText(picture, fr)).toBe("4K · HDR · HEVC");
  expect(pictureText({ ...picture, width: 1440, height: 1080, hdr: false, codec: "h264", hardware: false }, fr)).toBe("1080p · H.264 · décodée par le processeur");
  expect(pictureText({ ...picture, width: 720, height: 576, hdr: false, codec: "" }, fr)).toBe("720 × 576");
  expect(pictureText({ ...picture, width: 0, height: 0 }, fr)).toBe("");
});

test("times have hours when the video has some", () => {
  expect(clock(65.9, 600)).toBe("1:05");
  expect(clock(65, 3600)).toBe("0:01:05");
  expect(clock(3725, 0)).toBe("1:02:05");
});

test("values", () => {
  const settings = { ...defaults, audioDelay: -0.3, subtitleDelay: 1 };
  const say = (name: Parameters<typeof adjustText>[0], w = fr, locale = "fr-FR") => adjustText(name, settings, 1.25, w, locale);
  expect(say("speed")).toBe("1,25×");
  expect(say("speed", en, "en-US")).toBe("1.25×");
  expect(say("audioDelay").replace("−", "-")).toBe("-0,3\u00a0s");
  expect(say("subtitleDelay")).toBe("+1,0\u00a0s");
  expect(adjustText("audioDelay", defaults, 1, fr, "fr-FR")).toBe("0\u00a0s");
  expect(say("fit")).toBe("Entière");
});

test("both languages have the same words", () => {
  const shape = (value: unknown): unknown => (typeof value === "object" && value ? Object.fromEntries(Object.entries(value).map(([key, one]) => [key, shape(one)])) : typeof value);
  expect(shape(en)).toEqual(shape(fr));
  expect(wordsFor("de-DE")).toBe(en);
});
