import { describe, expect, test } from "vitest";
import { languages } from "../../i18n";
import fr from "../../i18n/fr";
import type { Card, Snapshot } from "../../types";
import { actionsOf, buildBrowse, buildConnect, buildDetail, buildQualities, buildSeasons, cardOf, refusalOf, sameServer, settingOf, type BrowseState, type DetailState } from "./seerr";
import { seerrTextsFor } from "./texts";
import type { Availability, Detail, Quality, Request, Season, SeerrSnapshot, Title } from "./types";

const text = seerrTextsFor(fr);
const snapshotOf = (status: SeerrSnapshot["status"] = "ready"): Snapshot =>
  ({ screen: "seerr", apps: [], settings: { unsaved: false }, seerr: { address: "http://nas:5055", status, ideas: { movies: null, series: null } } }) as unknown as Snapshot;
const title = (id: number, more: Partial<Title> = {}): Title => ({ kind: "movie", id, title: `Film ${id}`, year: 2020, poster: "", availability: "none", ...more });
const season = (number: number, availability: Availability = "none"): Season => ({ number, name: "", episodes: 8, availability, availability4k: "none" });
const request = (more: Partial<Request> = {}): Request =>
  ({ id: 1, title: title(1), state: "pending", seasons: [], by: "", created: "", progress: -1, fourK: false, cancellable: true, ...more });
const detail = (more: Partial<Detail> = {}): Detail =>
  ({ ...title(1), availability4k: "none", overview: "Résumé", backdrop: "", minutes: 126, genres: ["Drame"], rating: 7.84, seasons: [], requests: [], about: { released: "", digital: "", next: "", state: "", votes: 0, tagline: "", by: [], cast: [] }, ...more });
const browse = (more: Partial<BrowseState> = {}): BrowseState =>
  ({ source: "trending", chip: "", searched: "", items: [], focused: 0, loading: false, failed: false, notice: "", ...more });
const visit = (more: Partial<Detail> = {}, state: Partial<DetailState> = {}): DetailState =>
  ({ title: title(1), detail: detail(more), failed: false, qualities: [], sending: false, cancelling: false, ...state });
const quality = (profile: number, more: Partial<Quality> = {}): Quality => ({ server: 1, profile, name: `P${profile}`, fourK: false, usual: false, ...more });
const [hd, sd, uhd] = [quality(1, { usual: true }), quality(2), quality(3, { server: 2, fourK: true })];
const many = Array.from({ length: 300 }, (_, i) => title(i));

describe("the lists", () => {
  test("only the rows near the focus are drawn", () => {
    const view = buildBrowse(snapshotOf(), browse({ items: many, focused: 120 }), fr);
    expect(view.rows.map(({ at }) => at)).toEqual([17, 18, 19, 20, 21, 22]);
    expect(view.rows.flatMap(({ cells }) => cells).filter(({ focused }) => focused).map(({ index }) => index)).toEqual([120]);
  });

  test("a mark has a word and a sign, and nothing is said of what is not there", () => {
    const items = (["none", "pending", "processing", "partial", "available", "blocked"] as const).map((availability, i) => title(i, { availability }));
    const marks = buildBrowse(snapshotOf(), browse({ items }), fr).rows[0]!.cells.map(({ mark }) => mark);
    expect(marks[0]).toBeUndefined();
    expect(marks.slice(1).every((mark) => mark?.sign && mark.word)).toBe(true);
    expect(new Set(marks.slice(1).map((mark) => mark?.word)).size).toBe(5);
  });

  test("without a title, a chip has the focus and something is said", () => {
    for (const source of ["trending", "search", "requests"] as const) {
      for (const state of [{}, { loading: true }, { failed: true }]) {
        const view = buildBrowse(snapshotOf(), browse({ source, ...state }), fr);
        expect(view.chips.filter(({ focused }) => focused).map(({ id }) => id)).toEqual([source]);
        expect(view.message?.title).toBeTruthy();
      }
    }
  });

  test("a server that is away does not hide what is shown", () => {
    expect(buildBrowse(snapshotOf("offline"), browse({ items: many }), fr)).toMatchObject({ panel: undefined, note: text.stale });
    // Under the chips, which can still be used.
    expect(buildBrowse(snapshotOf("offline"), browse(), fr)).toMatchObject({ panel: undefined, message: { action: { button: fr.ok } } });
    expect(buildBrowse(snapshotOf("offline"), browse({ loading: true }), fr).message).toMatchObject({ busy: true });
    expect(buildBrowse(snapshotOf("connecting"), browse(), fr).message).toMatchObject({ busy: true });
    for (const status of ["refused", "unconfigured"] as const) {
      expect(buildBrowse(snapshotOf(status), browse({ items: many }), fr).panel?.title).toBe(text.panels[status].title);
    }
  });

  test("a page that failed says which button tries again, under the titles", () => {
    const view = buildBrowse(snapshotOf(), browse({ items: many.slice(0, 20), failed: true }), fr);
    expect(view.end).toEqual({ at: 4, text: text.moreFailed(fr.down), alert: true });
    expect(view.rows).not.toHaveLength(0);
  });

  test("a request tells its seasons, who asked and how far it is", () => {
    const items = [request({ title: title(1, { title: "" }), seasons: [3, 1], by: "Paul", state: "approved", progress: 0.426 }), request({ id: 2, state: "declined", fourK: true })];
    const [first, second] = buildBrowse(snapshotOf(), browse({ source: "requests", items }), fr).rows.map(({ cells }) => cells[0]!);
    expect(first).toMatchObject({ title: text.unnamed, details: "Saisons 1 et 3 · demandé par Paul", mark: { word: text.downloading }, progress: { words: "42 %" } });
    expect(second).toMatchObject({ mark: { word: text.states.declined }, details: "4K", progress: undefined });
  });
});

describe("a title", () => {
  test("offers what its state allows", () => {
    expect(actionsOf(visit())).toEqual(["request"]);
    expect(actionsOf(visit({ availability: "pending", requests: [request()] }))).toEqual(["cancel"]);
    expect(actionsOf(visit({ availability: "processing", requests: [request({ cancellable: false })] }))).toEqual([]);
    const tv = (availability: Availability, ...seasons: Season[]) => actionsOf(visit({ kind: "tv", availability, seasons }));
    expect(tv("none", season(1), season(2))).toEqual(["all", "seasons"]);
    expect(tv("none", season(1))).toEqual(["all"]);
    expect(tv("partial", season(1, "available"), season(2))).toEqual(["rest", "seasons"]);
    expect(tv("available", season(1, "available"))).toEqual([]);
    expect(tv("blocked", season(1))).toEqual([]);
    expect(actionsOf(visit({}, { detail: undefined }))).toEqual([]);
    expect(actionsOf(visit({}, { detail: undefined, failed: true }))).toEqual(["retry"]);
  });

  test("says why there is nothing to do, and how to leave", () => {
    for (const availability of ["processing", "partial", "available", "blocked"] as const) {
      expect(buildDetail(snapshotOf(), visit({ availability }), fr)).toMatchObject({ said: { text: text.nothing[availability] }, back: { button: fr.back } });
    }
    expect(buildDetail(snapshotOf(), visit({ kind: "tv" }), fr).said.text).toBe(text.nothing.none);
  });

  test("is summed up on one line", () => {
    expect(buildDetail(snapshotOf(), visit(), fr).facts).toBe("2020 · 2 h 06 · Drame · Note 7,8 sur 10");
    const about = { released: "2021-09-15", digital: "2022-01-17", next: "", state: "" as const, votes: 9, tagline: "", by: ["D. V."], cast: ["A", "B", "C", "D"].map((name) => ({ name, role: "", photo: "" })) };
    expect(buildDetail(snapshotOf(), visit({ about }, { ratings: { critics: 83, audience: 0, imdb: 8 } }), fr)).toMatchObject({
      facts: "15 septembre 2021 · 2 h 06 · Drame · Note 7,8 sur 10", more: ["Presse 83\u00a0% · IMDb 8,0 · En ligne le 17 janvier 2022", "De D. V. · Avec A, B, C"],
    });
    expect(buildDetail(snapshotOf(), visit({ minutes: 45, rating: 0, year: 0, overview: "" }), fr)).toMatchObject({ facts: "45 min · Drame", overview: text.detail.noOverview });
  });

  test("tells its download", () => {
    const requests = [request({ id: 2, cancellable: false }), request({ progress: 0.5, seasons: [2], by: "Paul", cancellable: false })];
    expect(buildDetail(snapshotOf(), visit({ availability: "processing", requests }), fr)).toMatchObject({ progress: { done: 0.5, words: "50 %" }, request: "Saison 2 · demandé par Paul" });
  });

  test("describes the request that can be cancelled, and names it before", () => {
    const requests = [request({ id: 2, by: "Camille", seasons: [4] }), request({ id: 1, by: "Paul", seasons: [1, 2], fourK: true })];
    const state = visit({ availability: "pending", requests }, { wanted: 1 });
    expect(buildDetail(snapshotOf(), state, fr).request).toBe("4K · Saisons 1 et 2 · demandé par Paul");
    expect(buildDetail(snapshotOf(), { ...state, wanted: undefined }, fr).request).toBe("Saison 4 · demandé par Camille");
    const asks = buildDetail(snapshotOf(), { ...state, asking: { request: requests[1]!, focused: 0 } }, fr).asks;
    expect(asks?.text).toContain("4K · Saisons 1 et 2 · demandé par Paul. ");
    const film = buildDetail(snapshotOf(), { ...state, asking: { request: request({ by: "Paul" }), focused: 0 } }, fr).asks;
    expect(film?.text).toMatch(/^Demandé par Paul\. /);
  });

  test("shows what the list knew while the rest comes", () => {
    const view = buildDetail(snapshotOf(), { ...visit(), detail: undefined }, fr);
    expect(view).toMatchObject({ name: "Film 1", facts: "2020", busy: true, said: { text: text.loading }, back: { button: fr.back } });
  });

  test("seasons that cannot be asked for say why", () => {
    const state = visit({ kind: "tv", seasons: [season(1, "available"), { ...season(2), name: "Le Retour" }] });
    const view = buildSeasons(state, [2], 1, snapshotOf(), fr);
    expect(view.rows).toMatchObject([
      { label: text.season.send(1), disabled: false },
      { label: "Saison 1", value: text.marks.available, disabled: true },
      { label: "Saison 2 : Le Retour", on: true, note: "8 épisodes" },
    ]);
    expect(view.rows[1]!.on).toBeUndefined();
    expect(view.help).toBe(text.season.taken.available);
    expect(buildSeasons(state, [], 0, snapshotOf(), fr)).toMatchObject({ rows: [{ disabled: true }, {}, {}], help: text.season.chooseHelp });
  });
});

describe("the quality", () => {
  const all = [hd, sd, uhd];
  const actions = (more: Partial<Detail>, state: Partial<DetailState> = { qualities: all }) => actionsOf(visit(more, state));

  test("is a choice after what asks, and only when there is one", () => {
    expect(actions({})).toEqual(["request", "quality"]);
    expect(actions({}, { qualities: [hd] })).toEqual(["request"]);
    expect(actions({ availability: "blocked" })).toEqual([]);
    expect(actions({ kind: "tv", seasons: [season(1), season(2)] })).toEqual(["all", "seasons", "quality"]);
  });

  test("the 4K version is judged on its own, and never asked for by itself", () => {
    expect(actions({ availability: "available" })).toEqual(["4k"]);
    expect(actions({ availability: "available" }, { qualities: [hd, sd] })).toEqual([]);
    expect(actions({ availability: "available", availability4k: "available" })).toEqual([]);
    expect(actions({ availability: "pending", requests: [request()] })).toEqual(["cancel", "4k"]);
    expect(actions({ availability: "available" }, { qualities: all, quality: uhd })).toEqual(["request"]);
    expect(actions({ availability4k: "processing" }, { qualities: all, quality: uhd })).toEqual(["quality"]);
    const seasons = [season(1, "available"), { ...season(2, "available"), availability4k: "available" as const }];
    expect(actions({ kind: "tv", availability: "available", seasons })).toEqual(["4k"]);
    expect(actions({ kind: "tv", availability: "available", seasons }, { qualities: all, quality: uhd })).toEqual(["rest", "seasons"]);
  });

  test("the buttons say what is chosen", () => {
    const labels = (state: Partial<DetailState>) => buildDetail(snapshotOf(), visit({}, { qualities: all, ...state }), fr).actions.map(({ label }) => label);
    expect(labels({})).toEqual(["Demander", "Qualité : par défaut"]);
    expect(labels({ quality: sd })).toEqual(["Demander", "Qualité : P2"]);
    expect(labels({ quality: uhd })).toEqual(["Demander en 4K", "Qualité : P3"]);
  });

  test("is listed with the usual one, the one in use and the 4K ones apart", () => {
    const view = buildQualities(visit({}, { qualities: all, quality: sd }), "1/2/false", snapshotOf(), fr);
    expect(view).toMatchObject({ focused: 2, help: text.quality.help });
    expect(view.rows).toMatchObject([
      { label: text.quality.byDefault, note: text.quality.byDefaultNote, used: false },
      { label: "P1", value: text.quality.usual, used: false },
      { label: "P2", value: "", used: true, heading: "" },
      { label: "P3", heading: "4K", disabled: false },
    ]);
  });

  test("tells a 4K version that is taken, and shows it alone when only it is left", () => {
    const taken = buildQualities(visit({ availability4k: "available" }, { qualities: all }), "2/3/true", snapshotOf(), fr);
    expect(taken.rows[3]).toMatchObject({ value: text.marks.available, disabled: true });
    expect(taken.help).toBe(text.quality.taken);
    expect(buildQualities(visit({ availability: "available" }, { qualities: all }), "", snapshotOf(), fr).rows.map(({ label }) => label)).toEqual(["P3"]);
  });

  test("the seasons follow the version", () => {
    const seasons = [season(1, "available"), { ...season(2), availability4k: "pending" as const }];
    const view = buildSeasons(visit({ kind: "tv", seasons }, { qualities: all, quality: uhd }), [1], 2, snapshotOf(), fr);
    expect(view.rows).toMatchObject([{ label: "Demander 1 saison en 4K" }, { on: true }, { value: text.season.marks.pending, disabled: true }]);
    expect(view.help).toBe(text.season.taken.pending);
  });
});

describe.each(Object.entries(languages))("%s", (_, t) => {
  test("words every refusal and every result", () => {
    for (const refusal of ["quota", "denied", "duplicate", "nothing", "blocked", "offline"] as const) expect(refusalOf(refusal, t)).toMatchObject({ text: expect.stringMatching(/\.$/), alert: true });
    const messages = (["", "missing", "address", "offline", "notseerr", "key", "failed"] as const).map((state) => buildConnect(undefined, "key", state, false, snapshotOf(), t).message);
    expect(new Set(messages).size).toBe(7);
  });

  test("the tile and the settings tell every state", () => {
    const card = { message: "" } as Card;
    for (const status of ["connecting", "ready", "refused", "offline"] as const) {
      expect(cardOf(card, snapshotOf(status), t).message).toBeTruthy();
      expect(settingOf(snapshotOf(status), t).value).toContain("nas");
    }
    const none = { ...snapshotOf(), seerr: { address: "", status: "unconfigured" } } as Snapshot;
    expect(cardOf(card, none, t).action.label).toBeTruthy();
    expect(settingOf(none, t)).toMatchObject({ value: seerrTextsFor(t).setting.none, summary: "" });
  });
});

test("the same server is known however it was typed", () => {
  const known = "http://192.168.1.10:5055";
  for (const typed of [known, `${known}/`, "192.168.1.10:5055", "192.168.1.10"]) expect(sameServer(typed, known), typed).toBe(true);
  for (const typed of ["", "https://192.168.1.10:5055", "192.168.1.11"]) expect(sameServer(typed, known), typed).toBe(false);
  expect(sameServer("", "")).toBe(false);
});
