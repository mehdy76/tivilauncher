<script lang="ts">
  import { onMount } from "svelte";
  import ActionHint from "../ActionHint.svelte";
  import type { Messages } from "../i18n";
  import { watchPads } from "./gamepad";
  import { loadSdk, type TwitchPlayer } from "./sdk";
  import { wordsFor } from "./words";

  // One of channel, video and clip is given.
  let {
    channel,
    video,
    clip,
    chat,
    t,
    close,
    click,
  }: {
    channel: string;
    video: string;
    clip: string;
    chat: boolean;
    t: Messages;
    close: () => void;
    /** Clicks at a place of the window, from 0 to 1. */
    click: (x: number, y: number) => void;
  } = $props();

  const startTimeout = 20_000;
  // With an advertisement to show first, Twitch often waits for a click on its play
  // button. It ignores play(), and says that it is not paused.
  const waitCheck = 1_000;
  const maxClicks = 3;
  const seekStep = 30; // seconds
  const seekRest = 700; // longer than a keyboard waits before repeating a key
  const words = $derived(wordsFor(t.locale));

  let status = $state<"opening" | "loading" | "playing" | "paused" | "ended" | "blocked">("opening");
  // Only the first value matters: the remote changes it afterwards.
  // svelte-ignore state_referenced_locally
  let wantsChat = $state(chat && !video && !clip);
  let width = $state(innerWidth);
  // The launcher may make the window a small picture.
  const withChat = $derived(wantsChat && width > screen.width / 2);
  let player: TwitchPlayer | undefined;
  // Of a video, in seconds.
  let position = $state(0);
  let duration = $state(0);
  let seeking = $state(false);
  let seekTimer: ReturnType<typeof setTimeout> | undefined;

  // Twitch does not start a video that something covers, not even a line of text:
  // nothing shows over the player while it loads.
  const message = $derived(
    {
      opening: "",
      loading: "",
      playing: "",
      paused: t.twitch.paused,
      ended: video ? words.videoEnded : t.twitch.ended,
      blocked: t.twitch.blocked,
    }[status],
  );
  const progress = $derived(!!video && duration > 0 && (seeking || status === "paused"));

  onMount(() => {
    const stopPads = watchPads(press);
    // A clip is a frame of its own: there is nothing to start or to follow.
    const timer = clip
      ? undefined
      : setTimeout(() => {
          if (status === "opening" || status === "loading") status = "blocked";
        }, startTimeout);
    const waitTimer = setInterval(checkWaiting, waitCheck);
    if (!clip) void start();
    // Were a frame from Twitch to take the focus, the remote would stop working.
    const refocus = () => setTimeout(() => window.focus());
    window.addEventListener("blur", refocus);
    return () => {
      stopPads();
      clearTimeout(timer);
      clearInterval(waitTimer);
      clearTimeout(seekTimer);
      window.removeEventListener("blur", refocus);
    };
  });

  /** The window may show seconds after its page has loaded. */
  function visible(): Promise<void> {
    return new Promise((resolve) => {
      const check = () => {
        if (document.visibilityState !== "visible") return;
        document.removeEventListener("visibilitychange", check);
        resolve();
      };
      document.addEventListener("visibilitychange", check);
      check();
    });
  }

  async function start(): Promise<void> {
    try {
      const sdk = await loadSdk();
      await visible(); // Twitch never starts a video in a hidden page
      status = "loading";
      player = new sdk.Player("player", {
        ...(video ? { video: `v${video}` } : { channel }),
        width: "100%",
        height: "100%",
        parent: ["localhost"],
        autoplay: true,
        muted: false,
        controls: false,
      });
      player.addEventListener("playing", () => (status = "playing"));
      player.addEventListener("pause", () => {
        if (status !== "playing") return;
        if (video && !seeking) readTimes();
        status = "paused";
      });
      player.addEventListener("ended", () => (status = "ended"));
      player.addEventListener("offline", () => (status = "ended"));
      player.addEventListener("playbackBlocked", () => (status = "blocked"));
    } catch {
      status = "blocked";
    }
  }

  let waited = 0;
  let clicks = 0;

  function checkWaiting(): void {
    const waiting = status === "loading" && player?.getPlayerState().playback === "Ready";
    waited = waiting ? waited + 1 : 0;
    // Not at the first sight: it may be about to start.
    if (waited < 2 || clicks >= maxClicks) return;
    const place = document.getElementById("player")?.getBoundingClientRect();
    if (!place) return;
    waited = 0;
    clicks++;
    click((place.left + place.width / 2) / innerWidth, (place.top + place.height / 2) / innerHeight);
  }

  function readTimes(): void {
    position = player?.getCurrentTime() ?? 0;
    duration = player?.getDuration() ?? 0;
  }

  // The steps add up, and the video moves once the key rests.
  function step(seconds: number): void {
    if (!player || (status !== "playing" && status !== "paused")) return;
    // Paused, the player may not have caught up with the last move yet.
    if (!seeking && status === "playing") readTimes();
    if (duration <= 0) return;
    position = Math.min(Math.max(position + seconds, 0), duration);
    seeking = true;
    clearTimeout(seekTimer);
    seekTimer = setTimeout(seek, seekRest);
  }

  function seek(): void {
    clearTimeout(seekTimer);
    if (!seeking) return;
    seeking = false;
    player?.seek(position);
  }

  function toggle(): void {
    seek();
    if (status === "playing") {
      player?.pause();
    } else if (status === "blocked") {
      location.reload();
    } else if (status !== "ended" && player) {
      status = "loading"; // uncovers the video
      player.play();
    }
  }

  /** The keys of the remote, of a keyboard and of a controller. */
  function press(key: string, repeat: boolean): boolean {
    const seekKey = !!video && (key === "ArrowLeft" || key === "ArrowRight");
    if (repeat && !seekKey) return false;
    if (key === "Escape" || key === "Backspace") close();
    else if (clip) return false;
    else if (seekKey) step(key === "ArrowLeft" ? -seekStep : seekStep);
    else if (key === "ArrowRight") wantsChat = !wantsChat;
    else if (key === "Enter" || key === " ") toggle();
    else return false;
    return true;
  }

  function onkeydown(event: KeyboardEvent): void {
    if (press(event.key, event.repeat)) event.preventDefault();
  }

  function oncontextmenu(event: MouseEvent): void {
    event.preventDefault();
    close();
  }

  const time = (seconds: number): string => {
    const s = Math.floor(seconds);
    const two = (n: number) => String(n).padStart(2, "0");
    return `${Math.floor(s / 3600)}:${two(Math.floor(s / 60) % 60)}:${two(s % 60)}`;
  };
</script>

<svelte:window bind:innerWidth={width} {onkeydown} {oncontextmenu} onclick={() => !clip && toggle()} />

<!-- Once it plays, the mouse goes through the player to the window: nothing has to
     cover it. Before that, Twitch may ask for a click of its own. -->
<main class={{ withChat, clickThrough: !!clip || status === "playing" || status === "paused" || status === "ended" }}>
  {#if clip}
    <iframe
      title="Twitch"
      tabindex="-1"
      allow="autoplay"
      src="https://clips.twitch.tv/embed?clip={encodeURIComponent(clip)}&parent=localhost&autoplay=true"
    ></iframe>
  {:else}
    <div id="player"></div>
  {/if}
  {#if withChat}
    <iframe
      class="chat"
      title={t.twitch.chat}
      tabindex="-1"
      src="https://www.twitch.tv/embed/{encodeURIComponent(channel)}/chat?parent=localhost&darkpopout"
    ></iframe>
  {/if}
  {#if clip}
    <!-- Nothing over a clip. -->
  {:else if status === "opening"}
    <p class="opening">{t.starting(channel || "Twitch")}</p>
  {:else if message || progress}
    <section class={{ progress }}>
      <h1>{message}</h1>
      {#if status === "paused" || status === "blocked"}
        <ActionHint action={{ button: t.ok, label: status === "paused" ? t.resume : t.retry }} />
      {/if}
      {#if progress}<ActionHint action={{ button: "◀ ▶", label: "30 s" }} />{/if}
      {#if status === "paused" && !video}<ActionHint action={{ button: t.twitch.right, label: t.twitch.chat }} />{/if}
      <ActionHint action={{ button: t.back, label: video ? words.close : t.twitch.live }} />
      {#if progress}
        <div class="times">
          <span>{time(position)}</span>
          <progress max={duration} value={position}></progress>
          <span>{time(duration)}</span>
        </div>
      {/if}
    </section>
  {/if}
</main>

<style>
  main {
    position: absolute;
    inset: 0;
    display: grid;
    grid-template-columns: 1fr;
    background: black;
  }

  main.withChat {
    grid-template-columns: 1fr calc(460 * var(--u));
  }

  #player {
    min-width: 0;
  }

  main :global(iframe) {
    width: 100%;
    height: 100%;
    border: 0;
  }

  main.clickThrough :global(iframe:not(.chat)) {
    pointer-events: none;
  }

  section.progress {
    flex-wrap: wrap;
    row-gap: calc(36 * var(--u));
  }

  .times {
    display: flex;
    flex-basis: 100%;
    align-items: center;
    gap: calc(32 * var(--u));
    font-size: calc(32 * var(--u));
    font-variant-numeric: tabular-nums;
  }

  progress {
    flex: 1;
    height: calc(12 * var(--u));
    appearance: none;
    border: 0;
    border-radius: calc(999 * var(--u));
    overflow: hidden;
    background: oklch(1 0 0 / 0.25);
  }

  progress::-webkit-progress-bar {
    background: transparent;
  }

  progress::-webkit-progress-value {
    background: var(--key);
  }

  .opening {
    position: absolute;
    left: calc(96 * var(--u));
    bottom: calc(54 * var(--u));
    margin: 0;
    color: var(--ink-soft);
    font-size: calc(32 * var(--u));
  }

  section {
    position: absolute;
    inset: auto 0 0;
    display: flex;
    align-items: center;
    gap: calc(56 * var(--u));
    padding: calc(140 * var(--u)) calc(96 * var(--u)) calc(64 * var(--u));
    background: linear-gradient(transparent, oklch(0 0 0 / 0.85) 60%);
  }

  h1 {
    margin: 0 auto 0 0;
    font-size: calc(56 * var(--u));
    font-weight: 700;
    letter-spacing: -0.02em;
  }
</style>
