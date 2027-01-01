// The sites where one video follows another, and fills the page.

interface Site {
  host: RegExp;
  /** Of the pages that are such a feed. The others are used like any page. */
  path: RegExp;
  next?: string;
  previous?: string;
  /** The button that one goes to first, among those next to the video. */
  like: string;
}

const sites: Site[] = [
  {
    host: /(^|\.)tiktok\.com$/,
    path: /^\/([a-z]{2}(-[a-z]+)?\/?)?(foryou|following|friends)?\/?$/i,
    next: '[data-e2e="feed-navigation-next"]',
    previous: '[data-e2e="feed-navigation-prev"]',
    like: '[data-e2e="like-icon"]',
  },
  {
    host: /(^|\.)instagram\.com$/,
    path: /^\/reels\/([\w-]+\/?)?$/,
    // Only its words tell it, in the language of the page.
    like: 'svg[aria-label="J’aime"], svg[aria-label="J\'aime"], svg[aria-label="Like"], svg[aria-label="Je n’aime plus"], svg[aria-label="Unlike"]',
  },
];

export const feedSite = ({ hostname, pathname }: Pick<Location, "hostname" | "pathname">): Site | undefined =>
  sites.find(({ host, path }) => host.test(hostname) && path.test(pathname));

const seen = ({ x, y, width, height }: DOMRect): number =>
  Math.max(0, Math.min(x + width, innerWidth) - Math.max(x, 0)) * Math.max(0, Math.min(y + height, innerHeight) - Math.max(y, 0));

/** The one that shows most. A post made of photos has none. */
export function shownVideo(): HTMLVideoElement | undefined {
  let best: HTMLVideoElement | undefined;
  let size = (innerWidth * innerHeight) / 20;
  for (const video of document.querySelectorAll("video")) {
    const area = seen(video.getBoundingClientRect());
    if (area > size) [best, size] = [video, area];
  }
  return best;
}

/** The one of the video that shows: each has its own. */
export function likeButton({ like }: Site): Element | undefined {
  const shown = [...document.querySelectorAll(like)].filter((element) => {
    const { top, bottom, width } = element.getBoundingClientRect();
    return width > 5 && top >= 0 && bottom <= innerHeight;
  });
  return shown.map((element) => element.closest("button, [role=button]") ?? element)[0];
}

const pace = 350;
let moved = 0;

/** Goes to the next video, or to the one before. */
export function step(site: Site, by: 1 | -1): void {
  // A button held would lose count of a page that still moves.
  if (Date.now() - moved < pace) return;
  moved = Date.now();
  const selector = by > 0 ? site.next : site.previous;
  const button = selector && document.querySelector<HTMLButtonElement>(selector);
  if (button && !button.disabled) return button.click();
  for (let item = document.elementFromPoint(innerWidth / 2, innerHeight / 2); item?.parentElement; item = item.parentElement) {
    const outer = item.parentElement;
    if (!getComputedStyle(outer).scrollSnapType.startsWith("y") || outer.scrollHeight <= outer.clientHeight) continue;
    outer.scrollBy({ top: by * item.getBoundingClientRect().height, behavior: "smooth" });
    return;
  }
}
