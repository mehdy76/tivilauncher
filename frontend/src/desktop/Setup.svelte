<script lang="ts">
  import logo from "../../../brand/logo/logo-horizontal.svg";
  import symbol from "../../../brand/logo/symbole.svg";
  import pattern from "../../../brand/trame/emboitee-tuile.svg";
  import { messagesFor } from "../i18n";
  import type { SetupBackend, SetupResult, SetupState } from "./backend";

  let { backend, state: pc, language }: { backend: SetupBackend; state: SetupState; language: string } = $props();

  const t = $derived(messagesFor(language).desktop.setup);
  let accepted = $state(false);
  let step = $state<"" | "installing" | SetupResult>("");
  let restartFailed = $state(false);
  const finished = $derived(step === "done" || step === "restart");
  const title = $derived(
    step === "done" ? t.doneTitle : step === "restart" ? t.restartTitle : pc.installed ? t.update : t.title,
  );

  async function install(): Promise<void> {
    step = "installing";
    step = await backend.install().catch(() => "failed" as const);
  }
</script>

<main>
  <div class="pattern" style:background-image={`url("${symbol}"), url("${pattern}")`}></div>
  <header>
    <img src={logo} alt="TiviLauncher" />
    <h1>{title}</h1>
    <p class="soft">{t.version(pc.version)}</p>
  </header>

  <div class="stack">
    {#if finished}
      <p>{step === "done" ? t.done : t.restart}</p>
      {#if restartFailed}<p class="alert" role="alert">{t.restartFailed}</p>{/if}
    {:else}
      <p>{t.intro}</p>
      <section class="stack">
        <h2>{t.tracingTitle}</h2>
        <p class="soft">{t.tracing}</p>
        {#if pc.tracing}
          <p>{t.tracingOn}</p>
        {:else}
          <label class="row"><input type="checkbox" bind:checked={accepted} disabled={step === "installing"} />{t.accept}</label>
        {/if}
      </section>
      {#if !pc.administrator}<p class="alert">{t.notAdministrator}</p>{/if}
      {#if step === "installing"}
        <p role="status">{t.installing}</p>
      {:else if step !== ""}
        <p class="alert" role="alert">{t.errors[step as keyof typeof t.errors]}</p>
      {:else if pc.oldVersion}
        <p class="alert">{t.old}</p>
      {/if}
    {/if}
  </div>

  <footer class="row">
    {#if step === "restart"}
      <button class="main" onclick={() => backend.restart().catch(() => (restartFailed = true))}>{t.restartNow}</button>
      <button onclick={() => backend.configure()}>{t.configure}</button>
    {:else if step === "done"}
      <button class="main" onclick={() => backend.configure()}>{t.configure}</button>
    {:else}
      <button
        class="main"
        onclick={install}
        disabled={step === "installing" || pc.oldVersion || (!pc.tracing && !accepted)}
      >
        {step !== "" && step !== "installing" ? t.retry : pc.installed ? t.installUpdate : t.install}
      </button>
    {/if}
    <button onclick={() => backend.close()} disabled={step === "installing"}>{t.close}</button>
  </footer>
</main>

<style>
  main {
    box-sizing: border-box;
    display: grid;
    grid-template: auto 1fr auto / 200px 1fr;
    gap: 24px 40px;
    min-height: 100%;
    padding: 40px 40px 40px 0;
  }

  /* The symbol, upright and turned over, one of them lit. The lit one has to
     cover one of the pattern: a tile is 144 x 210, the symbol 100 x 100. */
  .pattern {
    --tile: 102px;
    grid-row: 1 / -1;
    margin: -40px 0;
    background-repeat: no-repeat, repeat;
    background-size:
      calc(var(--tile) * 100 / 144) auto,
      var(--tile) auto;
    background-position:
      calc(14px + var(--tile)) calc(var(--tile) * 210 / 144),
      14px 0;
  }

  header img {
    display: block;
    height: 32px;
    margin-bottom: 28px;
  }

  .stack {
    align-content: start;
  }

  section {
    margin-top: 12px;
  }

  h1 {
    margin-bottom: 4px;
  }
</style>
