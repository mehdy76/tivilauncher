import { describe, expect, test } from "vitest";
import { languages } from "../i18n";
import { faceOf, keyNamed, phrase } from "./buttons";
import type { Kind } from "./device.svelte";
import { arrowsOf, turnOf } from "./pad";

const marked = (text: string, kind: Kind = "pad") => phrase(text, kind).map((part) => (part.button ? `[${part.text}]` : part.text)).join("");

describe("names of the buttons", () => {
  test.each(Object.entries(languages))("a controller has those of the remote: %s", (_, messages) => {
    expect([messages.ok, messages.back, messages.down, messages.home].map(keyNamed)).toEqual(["Enter", "Escape", "ArrowDown", "Home"]);
    expect(faceOf(messages.ok, "pad")).toEqual({ kind: "round", text: "A" });
    expect(faceOf(messages.back, "pad")).toEqual({ kind: "round", text: "B" });
  });

  test("what is not a button stays as it is", () => {
    expect(faceOf("Lecture", "pad")).toBeUndefined();
    expect(faceOf("constructor", "keyboard")).toBeUndefined();
  });

  test("a keyboard and a mouse", () => {
    expect(faceOf("OK", "remote")).toBeUndefined();
    expect(["OK", "Retour", "Bas"].map((name) => faceOf(name, "keyboard", "fr-FR"))).toMatchObject([{ text: "Entrée" }, { text: "Échap" }, { text: "↓" }]);
    expect(["OK", "Back"].map((name) => faceOf(name, "keyboard", "en-GB"))).toMatchObject([{ text: "Enter" }, { text: "Esc" }]);
    expect(["OK", "Retour", "Bas"].map((name) => faceOf(name, "mouse"))).toMatchObject([{ side: "left" }, { side: "right" }, { text: "↓" }]);
    expect([faceOf("Accueil", "keyboard", "fr-FR"), faceOf("Home", "keyboard", "en-GB"), faceOf("Accueil", "mouse")]).toMatchObject([{ text: "H" }, { text: "H" }, { side: "wheel" }]);
    expect(marked("OK : écouter ou arrêter · Maintenir OK : favori", "mouse")).toBe("[OK] : écouter ou arrêter · [Hold OK] : favori");
    expect(marked("In a page, hold OK to open the menu.", "mouse")).toBe("In a page, hold [OK] to open the menu.");
  });

  test("sentences", () => {
    expect(marked("OK : écouter ou arrêter · Maintenir OK : favori")).toBe("[OK] : écouter ou arrêter · Maintenir [OK] : favori");
    expect(marked("When you hold Home: a card")).toBe("When you hold [Home]: a card");
    expect(marked("OK ou Droite pour choisir")).toBe("[OK] ou [Droite] pour choisir");
    expect(marked("Press Back, and try again later.")).toBe("Press [Back], and try again later.");
    expect(marked("Appuyez sur Bas pour réessayer.")).toBe("Appuyez sur [Bas] pour réessayer.");
  });

  test("the same words may mean something else", () => {
    for (const text of ["Une application se retrouve dans Menu > Réglages.", "Home screen layout", "Back to the stream", "BOOKS", "ok"]) expect(marked(text)).toBe(text);
  });
});

describe("other buttons", () => {
  test("a trigger goes over several places, along the line if there is one", () => {
    expect(arrowsOf("PageDown", false)).toEqual(Array(4).fill({ key: "ArrowDown", repeat: true }));
    expect(arrowsOf("PageUp", true)[0]).toEqual({ key: "ArrowLeft", repeat: true });
  });

  test("the right stick is an arrow that is held", () => {
    expect(arrowsOf("ScrollLeft", false)).toEqual([{ key: "ArrowLeft", repeat: true }]);
    expect(arrowsOf("Enter", false)).toEqual([]);
  });

  test("LB and RB", () => expect(["PreviousTab", "NextTab", "PageUp"].map(turnOf)).toEqual([-1, 1, 0]));
});
