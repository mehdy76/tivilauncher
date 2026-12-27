import type { Direction } from "../../layouts";
import type { Box } from "./geometry";

const gap = 5;
const line = 4;
/** How long the ring follows its element closely after something moved. */
const following = 700;
const margin = 6;
const slowest = 260;
const fastest = 1500;
const speeding = 900;

/**
 * What is drawn over a page: the ring around what has the focus, and the pointer. The
 * page can neither style nor read them. Styles are set one by one, for the rules of the
 * page against styles in its text not to apply.
 */
export class Marks {
  private host: HTMLElement | undefined;
  private readonly ringed = document.createElement("div");
  private readonly arrow = document.createElement("div");
  private box: (() => Box | undefined) | undefined;
  private until = 0;
  private frame = 0;
  private at = { x: innerWidth / 2, y: innerHeight / 2 };
  private readonly held = new Map<Direction, number>();
  private time = 0;

  ring(box: () => Box | undefined): void {
    this.box = box;
    this.grab(false);
    this.front();
    this.ringed.style.display = "block";
    this.follow();
  }

  /** A slider that left and right now move. */
  grab(yes: boolean): void {
    this.ringed.style.background = yes ? "rgb(255 255 255 / 0.25)" : "transparent";
  }

  hide(): void {
    this.box = undefined;
    this.ringed.style.display = "none";
  }

  /** Shows the pointer, or puts it away. */
  pointer(shown: boolean): void {
    this.held.clear();
    if (shown) this.front();
    this.arrow.style.display = shown ? "block" : "none";
    this.place();
  }

  push(direction: Direction, held: boolean): void {
    if (!held) this.held.delete(direction);
    else {
      if (this.arrow.style.display !== "block") this.pointer(true);
      if (!this.held.has(direction)) this.held.set(direction, performance.now());
    }
    if (this.frame === 0 && this.held.size) {
      this.time = performance.now();
      this.frame = requestAnimationFrame(this.step);
    }
  }

  /** Where the pointer is, and which way it pushes against the edge of the page. */
  where() {
    const { x, y } = this.at;
    let [across, down] = [0, 0];
    if (this.held.has("left") && x <= margin) across = -1;
    if (this.held.has("right") && x >= innerWidth - margin) across = 1;
    if (this.held.has("up") && y <= margin) down = -1;
    if (this.held.has("down") && y >= innerHeight - margin) down = 1;
    return { x, y, across, down, moving: this.held.size > 0 };
  }

  private readonly step = (now: number): void => {
    this.frame = 0;
    if (this.held.size) {
      const by = Math.min(50, now - this.time) / 1000;
      for (const [direction, since] of this.held) {
        const speed = slowest + (fastest - slowest) * Math.min(1, (now - since) / speeding) ** 2;
        if (direction === "left") this.at.x -= speed * by;
        if (direction === "right") this.at.x += speed * by;
        if (direction === "up") this.at.y -= speed * by;
        if (direction === "down") this.at.y += speed * by;
      }
      this.at.x = Math.max(margin, Math.min(innerWidth - margin, this.at.x));
      this.at.y = Math.max(margin, Math.min(innerHeight - margin, this.at.y));
      this.place();
    }
    this.time = now;
    if (this.box) this.draw();
    if (this.held.size || (this.box && now < this.until)) this.frame = requestAnimationFrame(this.step);
  };

  private place(): void {
    this.arrow.style.transform = `translate(${this.at.x - 4}px, ${this.at.y - 3}px)`;
  }

  private draw(): void {
    const box = this.box?.();
    const { style } = this.ringed;
    if (!box) return this.hide();
    style.transform = `translate(${box.x - gap}px, ${box.y - gap}px)`;
    style.width = `${box.width + 2 * gap}px`;
    style.height = `${box.height + 2 * gap}px`;
  }

  private readonly follow = (): void => {
    if (!this.box) return;
    this.until = performance.now() + following;
    this.draw();
    if (this.frame === 0) this.frame = requestAnimationFrame(this.step);
  };

  /** Above everything of the page, dialogs and full screen included. */
  private front(): void {
    if (!this.host) this.build();
    const host = this.host!;
    if (!host.isConnected) document.documentElement.append(host);
    if (host.matches(":popover-open")) host.hidePopover();
    host.showPopover();
  }

  private build(): void {
    const host = (this.host = document.createElement("div"));
    host.popover = "manual";
    host.setAttribute("aria-hidden", "true");
    for (const [name, value] of Object.entries({
      all: "initial", position: "fixed", inset: "0", width: "100vw", height: "100vh", margin: "0", padding: "0", border: "0",
      background: "transparent", overflow: "hidden", "pointer-events": "none", "z-index": "2147483647",
    })) host.style.setProperty(name, value, "important");
    // Light, between two dark lines: it shows on any page.
    this.ringed.style.cssText = `position:absolute;left:0;top:0;box-sizing:border-box;display:none;border:${line}px solid #fff;border-radius:10px;outline:3px solid #14161c;box-shadow:inset 0 0 0 2px #14161c;`;
    this.arrow.style.cssText = "position:absolute;left:0;top:0;width:34px;height:44px;display:none;";
    const picture = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    picture.setAttribute("viewBox", "0 0 34 44");
    const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
    path.setAttribute("d", "M4 3v32l8-7 5.5 13 6.5-2.8L18.5 25.5H30Z");
    for (const [name, value] of Object.entries({ fill: "#fff", stroke: "#14161c", "stroke-width": "3", "stroke-linejoin": "round" })) path.setAttribute(name, value);
    picture.append(path);
    this.arrow.append(picture);
    host.attachShadow({ mode: "closed" }).append(this.ringed, this.arrow);
    addEventListener("scroll", this.follow, { capture: true, passive: true });
    addEventListener("resize", this.follow);
    // Pages move things for no reason that one can listen to.
    setInterval(this.follow, 1000);
  }
}
