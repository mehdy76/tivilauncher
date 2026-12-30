<script lang="ts">
  import { onMount } from "svelte";
  import { ask, onWord, post, reload, tell } from "./link";
  import { loadSdk, type TwitchPlayer } from "./sdk";
  import { groupFor, offers, type Quality } from "./quality";
  import type { Command, Kind, Status } from "./session.svelte";

  // One stream, alone in its window: Twitch stops a player that anything of its page
  // covers. What the user sees above comes from another window, see Overlay.svelte.
  let { id, kind, value, silent, starting }: {
    id: number;
    kind: Kind;
    value: string;
    /** For development. */
    silent: boolean;
    starting: string;
  } = $props();

  const startTimeout = 20_000;
  // With an advertisement to show first, Twitch often waits for a click on its play
  // button. It ignores play(), and says that it is not paused.
  const waitCheck = 1_000;
  const maxClicks = 3;
  /** To look for the button that confirms the content, a second apart. */
  const maxConfirms = 10;
  /** Else it is only paused. Twitch does so itself for a few seconds, after an advertisement. */
  const maxStopped = 3;
  const statusCheck = 300;
  /** The longest advertisements last 3 minutes. After that, the sign no longer holds. */
  const longestAd = 200_000;
  const soundWait = 1_000;
  /** The button goes through the qualities: only the last one is asked for. */
  const qualityWait = 900;
  const volume = 0.5; // what Twitch starts with
  const lowVolume = 0.08;

  let status = $state<Status>("opening");
  let player: TwitchPlayer | undefined;
  let sound = { muted: false, low: false };
  let soundKnown: () => void;
  const soundAsked = new Promise<void>((resolve) => (soundKnown = resolve));
  /** Since when the stream has no length, 0 while it has one. */
  let adSince = 0;
  let quality: Quality = "auto";
  let qualityLater: ReturnType<typeof setTimeout> | undefined;
  /** The ones told, to tell others only. */
  let told = "";
  /** Once is enough: asking again would stop the picture. */
  let asked = "auto";
  let waited = 0;
  let clicks = 0;
  let confirms = 0;
  let confirming = false;
  let asking = false;
  /** The user paused it. */
  let resting = false;
  /** It paused by itself. */
  let stopped = false;
  /** The launcher shows something else: nothing may play, and what did goes on afterwards. */
  let held = false;
  /** It was let go on, and does not play yet. */
  let waking = false;
  let late: ReturnType<typeof setTimeout> | undefined;

  onMount(() => {
    onWord((word) => {
      if (word.from === "overlay" && word.id === id) obey(word.command);
    });
    // Were a frame from Twitch to take the focus, the remote would stop working.
    const refocus = () => setTimeout(() => ask("/focus"));
    window.addEventListener("blur", refocus);
    window.addEventListener("focus", refocus);
    tell({ from: "stream", id, status, asking });
    if (kind === "clip") {
      // A frame of its own: there is nothing to start or to follow.
      become("playing");
      return;
    }
    giveTime();
    const waiting = setInterval(() => {
      if (held) return;
      goOn();
      checkWaiting();
      void checkWarning();
      sayAsking();
      applyQuality();
    }, waitCheck);
    const checking = setInterval(check, statusCheck);
    void start();
    return () => {
      clearTimeout(late);
      clearInterval(waiting);
      clearInterval(checking);
    };
  });

  /** It has so long to start. */
  function giveTime(): void {
    clearTimeout(late);
    late = setTimeout(() => {
      if (!held && (status === "opening" || status === "loading")) become("blocked");
    }, startTimeout);
  }

  function hold(on: boolean): void {
    if (held === on) return;
    held = on;
    waking = false;
    if (on) return void player?.pause();
    giveTime();
    if (resting) return; // by the user, before
    stopped = waking = status === "playing" || status === "ad";
    player?.play();
  }

  /** Twitch does not always obey the first time, after a long pause. */
  function goOn(): void {
    if (waking && status !== "paused") player?.play();
  }

  function become(next: Status): void {
    if (status === next) return;
    if (next === "ad") asked = "";
    status = next;
    tell({ from: "stream", id, status });
  }

  /** The window may show seconds after its page has loaded. */
  function visible(): Promise<void> {
    return new Promise((resolve) => {
      const look = () => {
        if (document.visibilityState !== "visible") return;
        document.removeEventListener("visibilitychange", look);
        resolve();
      };
      document.addEventListener("visibilitychange", look);
      look();
    });
  }

  async function start(): Promise<void> {
    try {
      const [sdk] = await Promise.all([loadSdk(), Promise.race([soundAsked, new Promise((done) => setTimeout(done, soundWait))])]);
      await visible(); // Twitch never starts a video in a hidden page
      become("loading");
      player = new sdk.Player("player", {
        ...(kind === "video" ? { video: `v${value}` } : { channel: value }),
        width: "100%",
        height: "100%",
        parent: ["localhost"],
        autoplay: true,
        muted: silent || sound.muted,
        controls: false,
      });
      player.addEventListener("ready", applySound);
      player.addEventListener("playing", playing);
      player.addEventListener("pause", () => {
        if (held) return;
        if (!resting) stopped = true;
        else if (status === "playing" || status === "ad") become("paused");
      });
      player.addEventListener("ended", () => become("ended"));
      player.addEventListener("offline", () => become("ended"));
      player.addEventListener("playbackBlocked", () => become("blocked"));
    } catch {
      become("blocked");
    }
  }

  function playing(): void {
    if (held) return void player?.pause(); // it started late
    resting = stopped = waking = false;
    confirms = 0;
    become(inAd() ? "ad" : "playing");
    applySound();
  }

  /** Twitch does not tell, but a live stream has no length during an advertisement: before it, or in the middle. */
  function inAd(): boolean {
    if (kind !== "channel" || player?.getDuration() !== 0) {
      adSince = 0;
      return false;
    }
    adSince ||= performance.now();
    return performance.now() - adSince < longestAd;
  }

  /** Twitch asks to confirm that the content is for the user: before or after the advertisement. */
  function warned(more: Status[] = []): boolean {
    if (!player || resting || !["loading", "ad", "playing", ...more].includes(status)) return false;
    return player.getPlayerState().playback === "Idle" && (stopped || player.getDuration() !== 0);
  }

  /** The page of Twitch is out of reach: the program looks for its button. */
  async function checkWarning(): Promise<void> {
    if (confirming || !warned()) return;
    if (confirms >= (stopped ? maxStopped : maxConfirms)) return become(stopped ? "paused" : "blocked");
    confirms++;
    confirming = true;
    await post(`/confirm?id=${id}`).catch(() => {});
    confirming = false;
  }

  /** The page of Twitch waits for a button: the mouse of the user can press it, whatever its name. */
  function sayAsking(): void {
    const playback = player?.getPlayerState().playback;
    const unanswered = playback === "Ready" && clicks >= maxClicks && ["loading", "blocked"].includes(status);
    const now = warned(["blocked", "paused"]) || unanswered;
    if (now === asking) return;
    asking = now;
    tell({ from: "stream", id, asking });
  }

  function check(): void {
    if (status === "ad" && !inAd() && !warned()) {
      become("playing");
      applySound();
    } else if (status === "playing" && inAd()) {
      // It says that it plays a little before it shows the advertisement.
      become("ad");
      applySound();
    }
    if (kind === "video" && player && (status === "playing" || status === "paused")) {
      tell({ from: "stream", id, position: player.getCurrentTime(), duration: player.getDuration() });
    }
  }

  function applySound(): void {
    player?.setMuted(silent || sound.muted);
    player?.setVolume(status === "ad" && sound.low ? lowVolume : volume);
  }

  /** Twitch does not know them before the stream itself, and forgets what was asked during an advertisement. */
  function applyQuality(): void {
    if (!player || status !== "playing") return;
    const list = player.getQualities();
    const known = offers(list);
    if (known.length === 0) return;
    if (JSON.stringify(known) !== told) {
      told = JSON.stringify(known);
      tell({ from: "stream", id, qualities: known });
    }
    const group = groupFor(list, quality);
    if (qualityLater || asked === group) return;
    asked = group;
    if (player.getQuality() !== group) player.setQuality(group);
  }

  function obey(command: Command): void {
    if (command.do === "sound") {
      sound = command;
      soundKnown();
      applySound();
    } else if (command.do === "quality") {
      if (command.quality === quality) return;
      quality = command.quality;
      clearTimeout(qualityLater);
      qualityLater = setTimeout(() => {
        qualityLater = undefined;
        applyQuality();
      }, qualityWait);
    } else if (command.do === "rest") hold(command.resting);
    else if (command.do === "retry") reload();
    else if (command.do === "pause") {
      resting = true;
      waking = false;
      player?.pause();
    } else if (command.do === "play") player?.play();
    else if (command.do === "seek") player?.seek(command.to);
  }

  function checkWaiting(): void {
    const waiting = status === "loading" && player?.getPlayerState().playback === "Ready";
    waited = waiting ? waited + 1 : 0;
    // Not at the first sight: it may be about to start.
    if (waited < 2 || clicks >= maxClicks) return;
    waited = 0;
    clicks++;
    ask(`/click?id=${id}&x=0.5&y=0.5`);
  }
</script>

{#if kind === "clip"}
  <iframe
    title="Twitch"
    tabindex="-1"
    allow="autoplay"
    src="https://clips.twitch.tv/embed?clip={encodeURIComponent(value)}&parent=localhost&autoplay=true&muted={silent}"
  ></iframe>
{:else}
  <div id="player"></div>
{/if}
{#if status === "opening"}<p>{starting}</p>{/if}

<style>
  div,
  iframe {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    border: 0;
  }

  #player :global(iframe) {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    border: 0;
  }

  p {
    position: absolute;
    left: calc(96 * var(--u));
    bottom: calc(54 * var(--u));
    margin: 0;
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
  }
</style>
