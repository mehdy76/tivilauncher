import { expect, test, vi } from "vitest";
import type { Backend } from "./backend";
import { carryOut } from "./orders";
import type { Intent } from "./types";

const calls = (controlled = true) => ({
  volume: vi.fn(), setVolume: vi.fn(), show: vi.fn(), openSite: vi.fn(), browse: vi.fn(), control: vi.fn(async () => controlled), makeNoise: vi.fn(),
});
const order = (backend: ReturnType<typeof calls>, intent: Partial<Intent>) =>
  carryOut(backend as unknown as Backend, { kind: "", app: "", text: "", number: 0, ...intent });

test("each order reaches the backend", async () => {
  const backend = calls();
  expect(await order(backend, { kind: "volume_set", number: 30 })).toBe("quiet");
  expect(backend.setVolume).toHaveBeenCalledWith(30);
  expect(await order(backend, { kind: "news" })).toBe("shown");
  expect(backend.show).toHaveBeenCalledWith("news");
  expect(await order(backend, { kind: "site", text: "arte.tv" })).toBe("shown");
  expect(backend.openSite).toHaveBeenCalledWith("arte.tv");
  expect(await order(backend, { kind: "browse", text: "tarte Tatin" })).toBe("shown");
  expect(backend.browse).toHaveBeenCalledWith("tarte Tatin");
  expect(await order(backend, { kind: "noise", text: "bruit de vache" })).toBe("quiet");
  expect(backend.makeNoise).toHaveBeenCalledWith("bruit de vache");
  expect(await order(backend, { kind: "ask", text: "?" })).toBe("other");
});

test("an application that cannot pause is told", async () => {
  expect(await order(calls(), { kind: "pause" })).toBe("quiet");
  expect(await order(calls(false), { kind: "next" })).toBe("nothing");
});
