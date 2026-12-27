import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { Device, echoTime } from "./device.svelte";

const press = (key: string, repeat = false) => ({ key, repeat });

describe("the device in use", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  test("follows what was pressed last", () => {
    const device = new Device();
    expect(device.pad).toBe(false);
    expect(device.controller(press("ArrowDown"))).toBe(true);
    expect(device.pad).toBe(true);
    vi.advanceTimersByTime(1000);
    expect(device.key(press("ArrowDown"))).toBe(true);
    vi.advanceTimersByTime(echoTime);
    expect(device.pad).toBe(false);
  });

  test("a press that arrives by both ways acts once, and the hints do not blink", () => {
    const device = new Device();
    device.controller(press("Enter"));
    expect(device.key(press("Enter"))).toBe(false);
    vi.advanceTimersByTime(1000);
    expect(device.pad).toBe(true);
    // The key first.
    expect(device.key(press("ArrowUp"))).toBe(true);
    vi.advanceTimersByTime(20);
    expect(device.controller(press("ArrowUp"))).toBe(false);
    vi.advanceTimersByTime(1000);
    expect(device.pad).toBe(true);
  });

  test("while a button is held, its echo does nothing", () => {
    const device = new Device();
    device.controller(press("Enter"), true);
    vi.advanceTimersByTime(2000);
    expect(device.key(press("Enter", true))).toBe(false);
    expect(device.release("Enter", false)).toBe(false);
    expect(device.release("Enter", true)).toBe(true);
    expect(device.key(press("Enter"))).toBe(true);
    expect(device.release("Enter", false)).toBe(true);
  });

  test("a direction that is held echoes for as long", () => {
    const device = new Device();
    device.controller(press("ArrowDown"));
    vi.advanceTimersByTime(400);
    expect(device.key(press("ArrowDown", true))).toBe(false);
  });

  test("the remote and a keyboard send the same keys: Go tells them apart, before or after", () => {
    const device = new Device();
    device.key(press("ArrowDown"));
    device.source("keyboard");
    expect(device.kind).toBe("keyboard");
    device.controller(press("ArrowUp"));
    device.source("remote");
    vi.advanceTimersByTime(1000);
    expect(device.kind).toBe("pad"); // the key was elsewhere, or an echo
    device.key(press("ArrowDown"));
    vi.advanceTimersByTime(echoTime);
    expect(device.kind).toBe("remote");
  });

  test("the mouse counts once it goes somewhere, and stays until a key", () => {
    const device = new Device();
    device.moved(3, 2);
    vi.advanceTimersByTime(1000);
    device.moved(3, 2);
    expect(device.kind).toBe("remote");
    device.moved(20, 10);
    expect(device.kind).toBe("mouse");
    device.follow("keyboard"); // a screen opens
    expect(device.kind).toBe("mouse");
    device.key(press("ArrowDown"));
    vi.advanceTimersByTime(echoTime);
    expect(device.kind).toBe("keyboard");
  });

  test("a stick that Steam makes a mouse is a controller", () => {
    const device = new Device();
    device.controller(press("ArrowDown"));
    device.moved(200, 0);
    expect(device.kind).toBe("pad");
  });

  test("the volume and Shift are not the remote", () => {
    const device = new Device();
    device.controller(press("ArrowDown"));
    for (const key of ["AudioVolumeUp", "MediaPlayPause", "Shift"]) expect(device.key(press(key))).toBe(true);
    vi.advanceTimersByTime(1000);
    expect(device.pad).toBe(true);
  });
});
