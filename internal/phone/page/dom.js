// The little that the screens of the TV need to draw themselves, and to be drawn
// again without losing where the finger is.

const handlers = ["onclick", "onsubmit", "onchange", "onscroll"];

/** An element. Properties are attributes, handlers, or variables of CSS ("--hue"). */
export function el(tag, properties = {}, ...children) {
  const node = document.createElement(tag);
  for (const [name, value] of Object.entries(properties)) {
    if (value === undefined || value === false) continue;
    if (handlers.includes(name)) node[name] = value;
    else if (name.startsWith("--")) node.style.setProperty(name, value);
    else node.setAttribute(name, value === true ? "" : value);
  }
  node.append(...children.flat(3).filter((child) => child || child === 0));
  return node;
}

/** A picture of the library of index.html. */
export function icon(name, kind = "") {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  const use = document.createElementNS("http://www.w3.org/2000/svg", "use");
  use.setAttribute("href", `#${kind ? "a" : "i"}-${name}`);
  svg.setAttribute("aria-hidden", "true");
  if (kind) svg.setAttribute("class", kind);
  svg.append(use);
  return svg;
}

const keyOf = (node) => node.dataset?.at;

/** Another picture in the same element would leave the old one until it is loaded. A new version of it may. */
const samePicture = (old, next) => old.nodeName !== "IMG" || old.src.split("?")[0] === next.src.split("?")[0];

/** Makes old look like next, and keeps what did not change: focus, scrolling, pictures. */
export function patch(old, next) {
  if (old.nodeName !== next.nodeName || keyOf(old) !== keyOf(next) || !samePicture(old, next)) {
    old.replaceWith(next);
    return;
  }
  // It draws itself: next only says that it stays.
  if (old.nodeType === Node.ELEMENT_NODE && next.hasAttribute("data-own")) return;
  if (old.nodeType === Node.TEXT_NODE) {
    if (old.data !== next.data) old.data = next.data;
    return;
  }
  for (const { name } of [...old.attributes]) {
    // An open dialog has it from showModal.
    if (name !== "style" && name !== "open" && !next.hasAttribute(name)) old.removeAttribute(name);
  }
  for (const { name, value } of next.attributes) {
    if (name !== "style" && old.getAttribute(name) !== value) old.setAttribute(name, value);
  }
  // As an attribute, the policy of the page would refuse it.
  if (old.style.cssText !== next.style.cssText) old.style.cssText = next.style.cssText;
  for (const name of handlers) if (old[name] !== next[name]) old[name] = next[name];
  fill(old, [...next.childNodes]);
}

/** Gives a node these children. Those with a "data-at" are followed when they move. */
export function fill(node, children) {
  const known = new Map([...node.childNodes].filter(keyOf).map((child) => [keyOf(child), child]));
  const wanted = new Set(children.map(keyOf).filter(Boolean));
  for (const [key, child] of known) if (!wanted.has(key)) child.remove();
  children.forEach((child, i) => {
    const old = known.get(keyOf(child));
    known.delete(keyOf(child));
    const here = node.childNodes[i];
    if (old) {
      if (old !== here) {
        // What moves in the page loses the focus.
        const active = old.contains(document.activeElement) && document.activeElement;
        node.insertBefore(old, here ?? null);
        if (active) active.focus({ preventScroll: true });
      }
      patch(old, child);
    } else if (here && !keyOf(here) && !keyOf(child)) patch(here, child);
    else node.insertBefore(child, here ?? null);
  });
  while (node.childNodes.length > children.length) node.lastChild.remove();
}
