// Where each saver is at a given time, in the pixels of a 1920x1080 screen. No
// state but that of the icons, for a simulated hour to be tested.

export const width = 1920;
export const height = 1080;

export interface Point {
  x: number;
  y: number;
}

const fraction = (n: number): number => n - Math.floor(n);

/** The i-th of a series of places that spreads evenly, in the box left by a margin. */
export function spot(i: number, w: number, h: number, margin = 60): Point {
  // The R2 sequence: the powers of the plastic number.
  return {
    x: margin + fraction(0.5 + i * 0.7548776662466927) * (width - w - 2 * margin),
    y: margin + fraction(0.5 + i * 0.5698402909980532) * (height - h - 2 * margin),
  };
}

/** 0 to 1 and back to 0: out of sight at both ends of a stay of length seconds. */
export const fade = (local: number, length: number, over = 2): number => Math.max(0, Math.min(1, local / over, (length - local) / over));

/** Back and forth between 0 and 1. */
const bounce = (p: number): number => (p % 2 < 1 ? p % 2 : 2 - (p % 2));

export const badge = { width: 300, height: 170 };
// Seconds to cross, without a common factor: both walls are only reached at once
// every 13 x 9 seconds, which is the perfect corner.
const crossX = 13;
const crossY = 9;
const head = 40;
export const cornerEvery = crossX * crossY;

export interface Badge extends Point {
  /** How many walls it has met. */
  bounces: number;
  /** The corner just reached, with how long ago. */
  corner?: Point & { since: number };
}

export function dvdAt(t: number): Badge {
  const at = (u: number): Point => ({
    x: bounce(u / crossX) * (width - badge.width),
    y: bounce(u / crossY) * (height - badge.height),
  });
  const u = t + head;
  const bounces = Math.floor(u / crossX) + Math.floor(u / crossY);
  const since = u % cornerEvery;
  const corner = u >= cornerEvery && since < 2.5 ? { ...at(u - since), since } : undefined;
  return { ...at(u), bounces, ...(corner && { corner }) };
}

// The screen cut out of the picture of a television, 476x352, as high as ours.
export const picture = { width: 1460, height: 1080 };
const sway = 240;

/** From one side to the other and back, too slowly to be noticed. */
export function televisionAt(t: number): Point {
  return { x: ((width - picture.width) / 2) * (1 + Math.sin((2 * Math.PI * t) / sway)), y: 0 };
}

export const emblem = { size: 170, stay: 20 };

/** The symbol drifts for a while, fades, and comes back elsewhere. */
export function logoAt(t: number, still = false): Point & { opacity: number } {
  const i = Math.floor(t / emblem.stay);
  const local = t - i * emblem.stay;
  const from = spot(i, emblem.size, emblem.size, 140);
  const way = still ? 0 : local * 6;
  return { x: from.x + Math.cos(i * 2.4) * way, y: from.y + Math.sin(i * 2.4) * way, opacity: fade(local, emblem.stay) };
}

export const clockBox = { width: 620, height: 300, stay: 60 };

export function clockAt(t: number): Point & { opacity: number } {
  const i = Math.floor(t / clockBox.stay);
  return { ...spot(i, clockBox.width, clockBox.height, 30), opacity: fade(t - i * clockBox.stay, clockBox.stay, 1.5) };
}

export const iconSize = 130;
const iconSpeed = 70;

export interface Body extends Point {
  vx: number;
  vy: number;
}

export const bodies = (count: number): Body[] =>
  Array.from({ length: count }, (_, i) => {
    // Four to a row, far enough apart.
    const angle = 0.6 + i * 2.4;
    return { x: 180 + (i % 4) * 460, y: 140 + Math.floor(i / 4) * 420, vx: Math.cos(angle) * iconSpeed, vy: Math.sin(angle) * iconSpeed };
  });

/** Moves the icons for dt seconds: they bounce off the edges and each other. */
export function step(all: Body[], dt: number): void {
  const [right, bottom] = [width - iconSize, height - iconSize];
  for (const body of all) {
    body.x += body.vx * dt;
    body.y += body.vy * dt;
  }
  for (let i = 0; i < all.length; i++) {
    for (let j = i + 1; j < all.length; j++) {
      const [a, b] = [all[i]!, all[j]!];
      const [dx, dy] = [b.x - a.x, b.y - a.y];
      const apart = Math.hypot(dx, dy) || 1;
      if (apart >= iconSize) continue;
      const [nx, ny] = [dx / apart, dy / apart];
      // They exchange their speed towards each other, if they still close in.
      const closing = (a.vx - b.vx) * nx + (a.vy - b.vy) * ny;
      if (closing > 0) {
        a.vx -= closing * nx;
        a.vy -= closing * ny;
        b.vx += closing * nx;
        b.vy += closing * ny;
      }
      const push = (iconSize - apart) / 2;
      a.x -= nx * push;
      a.y -= ny * push;
      b.x += nx * push;
      b.y += ny * push;
    }
  }
  for (const body of all) {
    if (body.x < 0 || body.x > right) body.vx = body.x < 0 ? Math.abs(body.vx) : -Math.abs(body.vx);
    if (body.y < 0 || body.y > bottom) body.vy = body.y < 0 ? Math.abs(body.vy) : -Math.abs(body.vy);
    body.x = Math.max(0, Math.min(right, body.x));
    body.y = Math.max(0, Math.min(bottom, body.y));
    // Collisions must not leave one still, nor make one race.
    const speed = Math.hypot(body.vx, body.vy);
    if (speed < 1) body.vx = iconSpeed;
    else {
      body.vx *= iconSpeed / speed;
      body.vy *= iconSpeed / speed;
    }
  }
}

export const starCount = 110;
const flight = 24;

/** A number between 0 and 1 with no visible pattern, the same at each call. */
const scatter = (n: number): number => fraction(Math.sin(n * 12.9898) * 43758.5453);

/** The stars at t: the point they come from wanders, so that nothing stays. */
export function starsAt(t: number): (Point & { size: number; light: number })[] {
  const cx = width / 2 + Math.sin(t / 37) * 420;
  const cy = height / 2 + Math.cos(t / 53) * 240;
  return Array.from({ length: starCount }, (_, i) => {
    const near = fraction(scatter(i + 1) + t / flight); // 0 far away, 1 passing by
    const angle = scatter(i + 200) * 2 * Math.PI;
    const reach = (60 + scatter(i + 400) * 260) / (1 - near * 0.93);
    return { x: cx + Math.cos(angle) * reach, y: cy + Math.sin(angle) * reach, size: 2 + near * 4, light: near };
  });
}
