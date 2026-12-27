// Hands a live stream to an <audio> element. Given the address, WebView2 reads it
// for about a minute before the first sound, so the page fetches it and passes the
// bytes on through MediaSource, which plays at once. A server that does not let
// pages read it (no CORS) is left to the element, slow as that is.

/** Seconds of sound kept behind, out of what Chromium allows to be buffered. */
const kept = 30;

export interface Outlet {
  /** Plays what the element is now given. slow: it may take a minute to start. */
  start(address: string, slow: boolean): void;
  /** The stream ended, or cannot be had. */
  broke(): void;
}

/** Returns what gives the stream up. */
export type Feed = (audio: HTMLAudioElement, url: string, outlet: Outlet) => () => void;

export const feed: Feed = (audio, url, { start, broke }) => {
  if (typeof MediaSource === "undefined") {
    start(url, true);
    return () => {};
  }
  const abort = new AbortController();
  let address = "";

  async function read(): Promise<void> {
    let response: Response;
    try {
      response = await fetch(url, { signal: abort.signal, cache: "no-store", referrerPolicy: "no-referrer" });
    } catch {
      if (!abort.signal.aborted) start(url, true);
      return;
    }
    const type = response.headers.get("content-type")?.split(";")[0] ?? "";
    if (!response.ok || !response.body) return broke();
    if (!MediaSource.isTypeSupported(type)) {
      abort.abort();
      return start(url, true);
    }
    const media = new MediaSource();
    const opened = new Promise((done) => media.addEventListener("sourceopen", done, { once: true }));
    start((address = URL.createObjectURL(media)), false);
    await opened;
    const buffer = media.addSourceBuffer(type);
    const done = () => new Promise((resolve) => buffer.addEventListener("updateend", resolve, { once: true }));
    const reader = response.body.getReader();
    for (;;) {
      const chunk = await reader.read();
      if (abort.signal.aborted) return;
      if (chunk.done) return broke();
      buffer.appendBuffer(chunk.value);
      await done();
      // An evening of radio would otherwise fill what a page may buffer.
      if (audio.currentTime > 2 * kept && buffer.buffered.length && buffer.buffered.start(0) < audio.currentTime - 2 * kept) {
        buffer.remove(0, audio.currentTime - kept);
        await done();
      }
    }
  }

  void read().catch(() => !abort.signal.aborted && broke());
  return () => {
    abort.abort();
    if (address) URL.revokeObjectURL(address);
  };
};
