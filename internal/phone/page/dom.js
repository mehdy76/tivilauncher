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

/** Makes old look like next, and keeps what did not change: focus, scrolling, pictures. */
export function patch(old, next) {
  if (old.nodeName !== next.nodeName || old.dataset?.at !== next.dataset?.at) {
    old.replaceWith(next);
    return;
  }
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

/** Gives a node these children. */
export function fill(node, children) {
  const before = [...node.childNodes];
  children.forEach((child, i) => (before[i] ? patch(before[i], child) : node.append(child)));
  for (const extra of before.slice(children.length)) extra.remove();
}
