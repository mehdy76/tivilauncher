import { expect, test, vi } from "vitest";
import { Shared } from "./outlet";

const element = (play: () => Promise<void>) => ({ src: "", play: vi.fn(play) }) as unknown as HTMLAudioElement;
const refusal = (name: string) => () => Promise.reject(new DOMException("", name));

test("one element serves for all, and is started once", async () => {
  const audio = element(refusal("AbortError"));
  const shared = new Shared(() => audio);
  shared.allow();
  await Promise.resolve();
  await Promise.resolve();
  shared.allow();
  expect(audio.play).toHaveBeenCalledTimes(1);
  expect(shared.take()).toBe(shared.take());
});

test("tries again after a refusal, but never touches what plays", async () => {
  const audio = element(refusal("NotAllowedError"));
  const shared = new Shared(() => audio);
  shared.allow();
  await new Promise((done) => setTimeout(done));
  shared.allow();
  expect(audio.play).toHaveBeenCalledTimes(2);
  await new Promise((done) => setTimeout(done));
  audio.src = "http://radio";
  shared.allow();
  expect(audio.play).toHaveBeenCalledTimes(2);
});
