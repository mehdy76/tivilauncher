<script lang="ts">
  import { onMount } from "svelte";
  import ActionHint from "../ActionHint.svelte";
  import type { Messages } from "../i18n";
  import { loadSdk, type TwitchPlayer } from "./sdk";

  let { channel, chat, t, close }: { channel: string; chat: boolean; t: Messages; close: () => void } = $props();

  const startTimeout = 20_000;

  let status = $state<"opening" | "loading" | "playing" | "paused" | "ended" | "blocked">("opening");
  // Only the first value matters: the remote changes it afterwards.
  // svelte-ignore state_referenced_locally
  let withChat = $state(chat);
  let player: TwitchPlayer | undefined;

  // Twitch does not start a video that something covers, not even a line of text:
  // nothing shows over the player while it loads.
  const message = $derived(
    { opening: "", loading: "", playing: "", paused: t.twitch.paused, ended: t.twitch.ended, blocked: t.twitch.blocked }[status],
  );

  onMount(() => {
    const timer = setTimeout(() => {
      if (status === "opening" || status === "loading") status = "blocked";
    }, startTimeout);
    void start();
    // Were a frame from Twitch to take the focus, the remote would stop working.
    const refocus = () => setTimeout(() => window.focus());
    window.addEventListener("blur", refocus);
    return () => {
      clearTimeout(timer);
      window.removeEventListener("blur", refocus);
    };
  });

  async function start(): Promise<void> {
    try {
      const sdk = await loadSdk();
      status = "loading";
      player = new sdk.Player("player", {
        channel,
        width: "100%",
        height: "100%",
        parent: ["localhost"],
        autoplay: true,
        muted: false,
        controls: false,
      });
      player.addEventListener("playing", () => (status = "playing"));
      player.addEventListener("pause", () => {
        if (status === "playing") status = "paused";
      });
      player.addEventListener("ended", () => (status = "ended"));
      player.addEventListener("offline", () => (status = "ended"));
      player.addEventListener("playbackBlocked", () => (status = "blocked"));
    } catch {
      status = "blocked";
    }
  }

  function onkeydown(event: KeyboardEvent): void {
    if (event.repeat) return;
    if (event.key === "Escape") {
      close();
    } else if (event.key === "ArrowRight") {
      withChat = !withChat;
    } else if (event.key === "Enter") {
      if (status === "playing") player?.pause();
      else if (status === "blocked") location.reload();
      else if (status !== "ended" && player) {
        status = "loading"; // uncovers the video
        player.play();
      }
    } else {
      return;
    }
    event.preventDefault();
  }
</script>

<svelte:window {onkeydown} />

<main class={{ withChat }}>
  <div id="player"></div>
  {#if withChat}
    <iframe
      title={t.twitch.chat}
      tabindex="-1"
      src="https://www.twitch.tv/embed/{encodeURIComponent(channel)}/chat?parent=localhost&darkpopout"
    ></iframe>
  {/if}
  {#if status === "opening"}
    <p class="opening">{t.starting(channel)}</p>
  {:else if message}
    <section>
      <h1>{message}</h1>
      {#if status !== "ended"}
        <ActionHint action={{ button: t.ok, label: status === "paused" ? t.resume : t.retry }} />
      {/if}
      {#if status === "paused"}<ActionHint action={{ button: t.twitch.right, label: t.twitch.chat }} />{/if}
      <ActionHint action={{ button: t.back, label: t.twitch.live }} />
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
