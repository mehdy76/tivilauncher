<script lang="ts">
  import logo from "../../../brand/logo/logo-horizontal.svg";
  import symbol from "../../../brand/logo/symbole.svg";
  import pattern from "../../../brand/trame/emboitee-tuile.svg";
  import { messagesFor } from "../i18n";
  import type { Extra, SetupBackend, SetupResult, SetupState } from "./backend";

  let { backend, state: initial, language }: { backend: SetupBackend; state: SetupState; language: string } = $props();

  const t = $derived(messagesFor(language).desktop.setup);
  const optional = ["desktop", "vacuumTube", "jellyfin", "voice", "assistant", "speech"] as const;
  // svelte-ignore state_referenced_locally
  let pc = $state(initial);
  // Never checked for the user: a trusted certificate, and a recording.
  let remote = $state({ filter: false, tracing: false, stopTracing: false });
  let filterMissing = $state(false);
  const offerFilter = $derived(!pc.filter || pc.filterOld);
  const readable = $derived(pc.filter || pc.tracing || remote.filter || remote.tracing);
  // Only the shortcut is offered checked: the others are large, and not ours.
  // svelte-ignore state_referenced_locally
  let wanted = $state({ desktop: !initial.installed, vacuumTube: false, jellyfin: false, voice: false, assistant: false, speech: false });
  let step = $state<"" | "installing" | "extra" | SetupResult>("");
  let missing = $state<string[]>([]);
  let extra = $state<Extra>("vacuumTube");
  let percent = $state(0);
  const busy = $derived(step === "installing" || step === "extra");
  let restartFailed = $state(false);
  const finished = $derived(step === "done" || step === "restart");
  const title = $derived(
    step === "done" ? t.doneTitle : step === "restart" ? t.restartTitle : pc.installed ? t.update : t.title,
  );

  async function install(): Promise<void> {
    step = "installing";
    const add = (option: (typeof optional)[number]) => wanted[option] && !pc[option];
    const filter = remote.filter && offerFilter;
    const result = await backend
      .install({
        desktop: add("desktop"),
        jellyfin: add("jellyfin"),
        voice: add("voice"),
        tracing: remote.tracing,
        filter,
        stopTracing: filter || remote.stopTracing,
      })
      .catch(() => "failed" as const);
    if (result === "done" || result === "restart") {
      const failed: (keyof typeof t.names)[] = [];
      const now = await backend.state().catch(() => pc);
      filterMissing = filter && (!now.filter || now.filterOld);
      if (add("jellyfin") && !now.jellyfin) failed.push("jellyfin");
      if (add("vacuumTube") && !(await installExtra("vacuumTube"))) failed.push("vacuumTube");
      if (add("voice") && !(await installExtra("voice"))) failed.push("voice");
      if (add("speech") && !(await installExtra("speech"))) failed.push("speech");
      if (add("assistant")) {
        // The model needs Ollama.
        if (!pc.ollama && !(await installExtra("ollama"))) failed.push("ollama", "model");
        else if (!(await installExtra("model"))) failed.push("model");
      }
      missing = failed.map((name) => t.names[name]);
    }
    step = result;
  }

  async function installExtra(name: Extra): Promise<boolean> {
    [extra, percent, step] = [name, 0, "extra"];
    const timer = setInterval(() => void backend.progress().then((now) => (percent = now), () => {}), 500);
    try {
      await backend.installExtra(name);
      return true;
    } catch {
      return false;
    } finally {
      clearInterval(timer);
    }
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
      {#if filterMissing}<p class="alert" role="alert">{t.filterMissing}</p>{/if}
      {#if missing.length > 0}<p class="alert" role="alert">{t.missing(missing.join(", "))}</p>{/if}
      {#if restartFailed}<p class="alert" role="alert">{t.restartFailed}</p>{/if}
    {:else}
      <p>{t.intro}</p>
      <section class="stack">
        <h2>{t.remoteTitle}</h2>
        {#if pc.filter}<p>{t.filterOn}</p>{:else}<p class="soft">{t.remote}</p>{/if}
        {#if offerFilter}
          <p class="soft">{t.filter}{#if pc.tracing}{" "}{t.filterStops}{/if}</p>
          <label class="row"><input type="checkbox" bind:checked={remote.filter} disabled={busy} />{pc.filter ? t.updateFilter : t.acceptFilter}</label>
        {:else if pc.tracing}
          <p class="soft">{t.filterStops}</p>
          <label class="row"><input type="checkbox" bind:checked={remote.stopTracing} disabled={busy} />{t.stopTracing}</label>
        {/if}
        {#if !pc.filter}
          <p class="soft">{t.tracing}</p>
          {#if pc.tracing}
            <p>{t.tracingOn}</p>
          {:else}
            <label class="row"><input type="checkbox" bind:checked={remote.tracing} disabled={busy} />{t.accept}</label>
          {/if}
        {/if}
      </section>
      <section class="stack">
        <h2>{t.optionsTitle}</h2>
        {#each optional as option (option)}
          {#if pc[option]}
            <label class="row soft"><input type="checkbox" checked disabled />{t.options[option]} – {t.present}</label>
          {:else}
            <label class="row"><input type="checkbox" bind:checked={wanted[option]} disabled={busy} />{option === "assistant" && pc.ollama ? t.modelOnly : t.options[option]}</label>
          {/if}
        {/each}
        <p class="soft">{t.extrasNote}</p>
      </section>
      {#if !pc.administrator}<p class="alert">{t.notAdministrator}</p>{/if}
    {/if}
  </div>

  <footer class="stack">
    {#if !finished}
      {#if step === "installing"}
        <p role="status">{wanted.jellyfin || wanted.voice || remote.filter ? t.installingMore : t.installing}</p>
      {:else if step === "extra"}
        <p role="status">{t.installingExtra(t.names[extra], percent)}</p>
      {:else if step !== ""}
        <p class="alert" role="alert">{t.errors[step as keyof typeof t.errors]}</p>
      {:else if pc.oldVersion}
        <p class="alert">{t.old}</p>
      {/if}
    {/if}
    <div class="row">
      {#if step === "restart"}
        <button class="main" onclick={() => backend.restart().catch(() => (restartFailed = true))}>{t.restartNow}</button>
        <button onclick={() => backend.configure()}>{t.configure}</button>
      {:else if step === "done"}
        <button class="main" onclick={() => backend.configure()}>{t.configure}</button>
      {:else}
        <button
          class="main"
          onclick={install}
          disabled={busy || pc.oldVersion || !readable}
        >
          {step !== "" && !busy ? t.retry : pc.installed ? t.installUpdate : t.install}
        </button>
      {/if}
      <button onclick={() => backend.close()} disabled={busy}>{t.close}</button>
    </div>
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

  /* Always in sight, with what is going on, on a screen too low for the rest. */
  footer {
    position: sticky;
    bottom: 0;
    margin-bottom: -40px;
    padding: 12px 0 40px;
    background: var(--ground);
  }

  section {
    margin-top: 12px;
  }

  h1 {
    margin-bottom: 4px;
  }
</style>
