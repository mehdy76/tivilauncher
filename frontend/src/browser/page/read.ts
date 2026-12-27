export interface Article {
  title: string;
  blocks: { kind: "title" | "text" | "point"; text: string }[];
}

const enough = 500;
const most = 60_000;
/** Text around an article rather than in it. */
const outside = "nav, aside, footer, form, figure, dialog, button, [aria-hidden=true], [role=complementary], [role=navigation]";

/** The text of an article, without what is around. Undefined when there is none. */
export function read(): Article | undefined {
  let best: Article["blocks"] = [];
  let size = 0;
  for (const root of document.querySelectorAll<HTMLElement>("[itemprop=articleBody], article, main, [role=main]")) {
    const blocks: Article["blocks"] = [];
    let length = 0;
    for (const element of root.querySelectorAll<HTMLElement>("h2, h3, p, blockquote, li")) {
      if (element.closest(outside) || element.querySelector("p, li") || !element.checkVisibility()) continue;
      const text = element.innerText.replace(/\s+/g, " ").trim();
      const kind = /^h/i.test(element.localName) ? "title" : element.localName === "li" ? "point" : "text";
      // Lists of links are menus.
      if (!text || (kind === "point" && text.length < 60) || length > most) continue;
      blocks.push({ kind, text });
      if (kind === "text") length += text.length;
    }
    // The first ones are the closest to the text.
    if (length > size * 1.2) [best, size] = [blocks, length];
  }
  if (size < enough) return undefined;
  const title = document.querySelector<HTMLElement>("article h1, main h1, h1")?.innerText || document.title;
  return { title: title.replace(/\s+/g, " ").trim(), blocks: best };
}
