import { afterEach, beforeEach, describe, expect, test } from "vitest";
import { wordsFor as browserWords } from "./browser/words";
import { languages, messagesFor } from "./i18n";
import { filesTextsFor } from "./modules/files/texts";
import { qbittorrentTextsFor } from "./modules/qbittorrent/texts";
import { seerrTextsFor } from "./modules/seerr/texts";
import { weatherTextsFor } from "./modules/weather/texts";
import { wordsFor as playerWords } from "./player/words";
import { radioTextsFor } from "./radio/radio.texts";
import { assistantLanguages } from "./screens/assistant";
import { browserTextsFor } from "./screens/browser.texts";
import { connectionsTextsFor } from "./screens/connections.texts";
import { discoverTextsFor } from "./screens/discover";
import { newsTextsFor } from "./screens/news.texts";
import { photoTextsFor } from "./screens/photos.texts";
import { statsTextFor } from "./screens/stats";
import { twitchTextsFor } from "./screens/twitch/texts";
import { systemOf, useSystem } from "./system";
import { wordsFor as videoWords } from "./video/words";

test("the system is that of the web view, unless the simulator forces one", () => {
  expect(systemOf("Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/605.1.15")).toBe("linux");
  expect(systemOf("Mozilla/5.0 (X11; Ubuntu; Linux x86_64) AppleWebKit/605.1.15")).toBe("linux");
  expect(systemOf("Mozilla/5.0 (Windows NT 10.0; Win64; x64) Edg/140.0")).toBe("windows");
  expect(systemOf("Mozilla/5.0 (Linux; Android 15) Mobile")).toBe("windows");
  expect(systemOf("Mozilla/5.0 (Windows NT 10.0)", "?system=linux")).toBe("linux");
  expect(systemOf("Mozilla/5.0 (X11; Linux x86_64)", "?system=windows")).toBe("windows");
});

/** Every text, those of functions with sample values too. The desktop windows have their own tests. */
function texts(value: unknown, path: string, found: [string, string][] = []): [string, string][] {
  if (typeof value === "string") found.push([path, value]);
  else if (typeof value === "function") {
    for (const sample of [["x", "y", "z"], [1, 2, 3], [2, "x", 3], [true], [false]]) {
      let said: unknown;
      try {
        said = (value as (...args: unknown[]) => unknown)(...sample);
      } catch {
        continue; // made for another kind of value
      }
      texts(said, `${path}()`, found);
    }
  } else if (value && typeof value === "object") {
    for (const [key, inside] of Object.entries(value)) texts(inside, `${path}.${key}`, found);
  }
  return found;
}

const all = (language: string): [string, string][] => {
  const t = messagesFor(language);
  const { desktop: _, ...tv } = t;
  return texts(
    {
      tv, files: filesTextsFor(t), qbittorrent: qbittorrentTextsFor(t), seerr: seerrTextsFor(t), weather: weatherTextsFor(t),
      player: playerWords(t.locale), video: videoWords(t.locale), overlay: browserWords(t.locale), radio: radioTextsFor(language),
      assistant: assistantLanguages[language], browser: browserTextsFor(language), connections: connectionsTextsFor(language),
      discover: discoverTextsFor(language), news: newsTextsFor(language), photos: photoTextsFor(language), stats: statsTextFor(language), twitch: twitchTextsFor(language),
    },
    language,
  );
};

/** What is only there on Windows. */
const windows = /Windows|Start menu|menu Démarrer|install-\w+\.ps1|Effets d’animation|Animation effects/;

describe.each(Object.keys(languages))("in %s", (language) => {
  beforeEach(() => useSystem("linux"));
  afterEach(() => useSystem("windows"));

  test("no text of Linux names what only Windows has", () => {
    const found = all(language);
    expect(found.length).toBeGreaterThan(500);
    expect(found.filter(([, text]) => windows.test(text))).toEqual([]);
  });

  test("the texts of Windows are left as they were", () => {
    useSystem("windows");
    expect(all(language).some(([, text]) => windows.test(text))).toBe(true);
  });
});
