<script lang="ts">
  import { languages, messagesFor } from "../i18n";
  import { layoutNames } from "../layouts";
  import { bare, sameServer } from "../modules/qbittorrent/address";
  import { keyboardNames } from "../screens/keyboard";
  import { applyTheme, themeNames } from "../themes";
  import { moved, newApp } from "./apps";
  import type { ConfigBackend, ConfigState, Models, Part, Refused, Remote } from "./backend";
  import { absent, chosen, defaults, ollamaChoices } from "./models";
  import { setLanguage } from "./mount";
  import { onLinux } from "../system";
  import { configTexts } from "./texts";

  interface Props {
    backend: ConfigBackend;
    initial: ConfigState;
    uninstalling: boolean;
  }
  let { backend, initial, uninstalling }: Props = $props();

  // svelte-ignore state_referenced_locally
  let pc = $state(initial);
  // svelte-ignore state_referenced_locally
  let settings = $state(initial.settings);
  let saving = $state(false);
  let refused = $state<Refused>("");
  let editing = $state("");
  let server = $state<"" | "checking" | "reachable" | "unreachable">("");
  // svelte-ignore state_referenced_locally
  let ownTwitch = $state(initial.settings.clientId !== "");
  let boots = $state<"" | "confirm" | "busy" | Awaited<ReturnType<ConfigBackend["setBoots"]>>>("");
  // Typed, then forgotten: the key is not one of the settings.
  let typed = $state<Record<Remote, string>>({ claude: "", groq: "" });
  let keyErrors = $state<Partial<Record<Remote, Awaited<ReturnType<ConfigBackend["saveKey"]>>>>>({});
  // svelte-ignore state_referenced_locally
  let torrents = $state({ address: bare(initial.qbittorrent.url) || "localhost:8080", user: initial.qbittorrent.user, password: "" });
  let torrentsError = $state<"" | "busy" | Awaited<ReturnType<ConfigBackend["connectQBittorrent"]>>>("");
  /** The password that is kept goes with its address only. */
  const torrentsKept = $derived(pc.qbittorrent.url !== "" && sameServer(torrents.address, pc.qbittorrent.url));
  let google = $state({ id: "", secret: "" });
  let googleError = $state<Awaited<ReturnType<ConfigBackend["saveYouTube"]>>>("");
  // svelte-ignore state_referenced_locally
  let removal = $state<"" | "confirm" | "busy" | Awaited<ReturnType<ConfigBackend["uninstall"]>>>(uninstalling && !onLinux() ? "confirm" : "");

  const messages = $derived(messagesFor(settings.ui.language));
  const t = $derived(configTexts(messages.desktop.config, settings.ui.language));
  const names = $derived(messages.settings.names);
  /** Groups are named and sorted like those of the TV. */
  const groups = $derived(messages.settings.menu.names);

  $effect(() => {
    applyTheme(settings.ui.theme);
    setLanguage(messages);
  });

  let models = $state<Models>();
  let otherModel = $state(false);
  let downloading = $state(false);
  let downloadFailed = $state(false);
  let percent = $state(0);
  const model = $derived(settings.assistant.model.trim() || defaults.ollama);
  const ollama = $derived(models ? ollamaChoices(models) : [{ id: model, gb: 0 }]);
  const other = $derived(otherModel || !chosen(ollama, model));
  /** The engine in use if it is over the Internet, and its models. */
  const remote = $derived(settings.assistant.engine === "claude" || settings.assistant.engine === "groq" ? settings.assistant.engine : undefined);
  const remoteModel = $derived(remote ? settings.assistant[`${remote}Model`] || defaults[remote] : "");
  const remoteModels = $derived(remote ? [...new Set([...(models?.[remote] ?? []).map(({ id }) => id), remoteModel])] : []);
  /** Those whose key can be changed: one that is kept can always be forgotten. */
  const keyed = $derived((["groq", "claude"] as const).filter((id) => id === remote || pc.keys[id]));

  const findModels = async (): Promise<void> => void (models = await backend.models().catch(() => models));
  void findModels();

  /** From the list, whose "input" event has already asked to save. */
  function chooseModel(id: string): void {
    downloadFailed = false;
    otherModel = id === "other";
    if (!otherModel) settings.assistant.model = id;
  }

  async function download(): Promise<void> {
    [downloading, downloadFailed, percent] = [true, false, 0];
    const timer = setInterval(() => void backend.progress().then((now) => (percent = now), () => {}), 500);
    const works = await backend.download(model).catch(() => false);
    clearInterval(timer);
    await findModels();
    [downloading, downloadFailed] = [false, !works];
  }

  /** The part being downloaded, one at a time, and how the last one went. */
  let installing = $state<Part>();
  let parts = $state<Partial<Record<Part, "installed" | "failed">>>({});

  async function installPart(name: Part): Promise<void> {
    installing = name;
    delete parts[name];
    parts[name] = (await backend.installPart(name).catch(() => false)) ? "installed" : "failed";
    installing = undefined;
  }

  let changedMeanwhile = false;

  /** Saves after each change, at once: the window may close right after. */
  async function changed(): Promise<void> {
    if (saving) {
      changedMeanwhile = true;
      return;
    }
    saving = true;
    do {
      changedMeanwhile = false;
      // Lists and checkboxes are bound to the "change" event, which follows this
      // "input" one in the same task: a microtask, like tick(), would be too early.
      await new Promise((done) => setTimeout(done));
      const result = await backend
        .save($state.snapshot(settings))
        .catch(() => ({ refused: "file" as const, missing: pc.missing }));
      refused = result.refused;
      pc.missing = result.missing;
    } while (changedMeanwhile);
    saving = false;
  }

  async function addApp(): Promise<void> {
    const path = await backend.pickProgram(t.addApp);
    if (!path) return;
    const app = newApp(path, settings.apps);
    settings.apps.push(app);
    editing = app.id;
    changed();
  }

  async function browse(entry: { exe: string }): Promise<void> {
    const path = await backend.pickProgram(t.program);
    if (!path) return;
    entry.exe = path;
    changed();
  }

  async function addStartup(): Promise<void> {
    const path = await backend.pickProgram(t.addStartup);
    if (!path) return;
    settings.startup.push({ exe: path, args: "" });
    changed();
  }

  let folderPath = $state("");

  function addFolder(path: string): void {
    if (!path.trim() || settings.photos.includes(path.trim())) return;
    settings.photos.push(path.trim());
    folderPath = "";
    changed();
  }

  async function checkServer(): Promise<void> {
    server = "checking";
    const asked = settings.server;
    const answers = await backend.checkServer(asked).catch(() => false);
    if (asked === settings.server) server = answers ? "reachable" : "unreachable";
  }

  async function saveKey(engine: Remote): Promise<void> {
    keyErrors[engine] = await backend.saveKey(engine, typed[engine]).catch(() => "failed" as const);
    if (keyErrors[engine] !== "") return;
    typed[engine] = "";
    pc.keys[engine] = true;
  }

  async function forgetKey(engine: Remote): Promise<void> {
    const gone = await backend.forgetKey(engine).catch(() => false);
    keyErrors[engine] = gone ? "" : "failed";
    if (gone) pc.keys[engine] = false;
  }

  async function saveGoogle(): Promise<void> {
    googleError = await backend.saveYouTube(google.id, google.secret).catch(() => "failed" as const);
    if (googleError !== "") return;
    google = { id: "", secret: "" };
    pc.youtube = true;
  }

  async function forgetGoogle(): Promise<void> {
    const gone = await backend.forgetYouTube().catch(() => false);
    googleError = gone ? "" : "failed";
    if (gone) pc.youtube = false;
  }

  async function connectTorrents(): Promise<void> {
    const { address, user, password } = $state.snapshot(torrents);
    torrentsError = "busy";
    // Without a name, the one that qBittorrent gives by itself.
    const name = user.trim() || (password ? "admin" : "");
    torrentsError = await backend.connectQBittorrent(address.trim(), name, password, torrentsKept && password === "").catch(() => "failed" as const);
    if (torrentsError !== "") return;
    pc.qbittorrent = { url: address.trim(), user: name };
    torrents = { address: bare(address), user: name, password: "" };
  }

  async function forgetTorrents(): Promise<void> {
    const gone = await backend.forgetQBittorrent().catch(() => false);
    torrentsError = gone ? "" : "failed";
    if (!gone) return;
    pc.qbittorrent = { url: "", user: "" };
    torrents.user = torrents.password = "";
  }

  async function setBoots(on: boolean): Promise<void> {
    boots = "busy";
    boots = await backend.setBoots(on).catch(() => "failed" as const);
    if (boots === "") pc.boots = on;
  }

  async function reset(): Promise<void> {
    pc = await backend.reset().catch(() => pc);
    settings = pc.settings;
    ownTwitch = settings.clientId !== "";
  }

  async function uninstall(): Promise<void> {
    removal = "busy";
    removal = await backend.uninstall().catch(() => "failed" as const);
  }
</script>

{#snippet alert(field: Refused)}
  {#if refused === field && field !== ""}<p class="alert" role="alert">{t.refused[field]}</p>{/if}
{/snippet}

{#if removal !== ""}
  <main class="alone">
    <h1>{removal === "done" ? t.uninstalled : t.uninstallTitle}</h1>
    <p>{removal === "done" ? t.uninstalledText : t.uninstallText}</p>
    {#if removal === "busy"}
      <p role="status">{t.uninstalling}</p>
    {:else if removal !== "done" && removal !== "confirm"}
      <p class="alert" role="alert">{t.uninstallErrors[removal]}</p>
    {/if}
    <div class="row">
      {#if removal === "done"}
        <button class="main" onclick={() => backend.close()}>{t.close}</button>
      {:else}
        <button onclick={() => (removal = "")} disabled={removal === "busy"}>{t.cancel}</button>
        <button onclick={uninstall} disabled={removal === "busy"}>{t.uninstallYes}</button>
      {/if}
    </div>
  </main>
{:else if pc.broken}
  <main class="alone">
    <h1>{t.brokenTitle}</h1>
    <p>{t.broken}</p>
    <div class="row"><button class="main" onclick={reset}>{t.reset}</button></div>
  </main>
{:else}
  <main class="page" oninput={changed}>
    <header>
      <div class="grow">
        <h1>{t.title}</h1>
        <p class="soft">{t.applied}</p>
      </div>
      <p class={refused ? "alert" : "soft"} role="status">
        {saving ? t.saving : refused ? t.unsaved : t.saved}
      </p>
    </header>

    <section>
      <h2>{groups.look}</h2>
      <div class="fields">
        <label>
          {t.theme}
          <select bind:value={settings.ui.theme}>
            {#each themeNames as id (id)}<option value={id}>{names[id] ?? id}</option>{/each}
          </select>
        </label>
        <label>
          {t.layout}
          <select bind:value={settings.ui.layout}>
            {#each layoutNames as id (id)}<option value={id}>{names[id] ?? id}</option>{/each}
          </select>
        </label>
        <label>
          {t.language}
          <select bind:value={settings.ui.language}>
            {#each Object.entries(languages) as [id, { name }] (id)}<option value={id}>{name}</option>{/each}
          </select>
        </label>
      </div>
    </section>

    <section>
      <div>
        <h2>{groups.home}</h2>
        <p class="soft">{t.appsHelp}</p>
      </div>
      <ul>
        {#each settings.apps as app, i (app.id)}
          <li style:--hue={app.hue}>
            <div class="row">
              <i class="swatch"></i>
              <div class="grow">
                <strong>{app.name || "…"}</strong>
                {#if pc.missing.includes(app.id)}
                  <span class="alert">{t.missing}</span>
                {:else if app.url}
                  <span class="soft">{app.url}</span>
                {:else if app.view}
                  <span class="soft">{t.builtIn}</span>
                {/if}
              </div>
              <label class="row">
                <input
                  type="checkbox"
                  aria-label={t.show(app.name)}
                  bind:checked={() => !app.hidden, (shown) => (app.hidden = !shown)}
                />
                <span aria-hidden="true">{t.shown}</span>
              </label>
              <button
                class="arrow"
                aria-label={t.up(app.name)}
                disabled={i === 0}
                onclick={() => ((settings.apps = moved(settings.apps, i, -1)), changed())}>↑</button
              >
              <button
                class="arrow"
                aria-label={t.down(app.name)}
                disabled={i === settings.apps.length - 1}
                onclick={() => ((settings.apps = moved(settings.apps, i, 1)), changed())}>↓</button
              >
              <button aria-expanded={editing === app.id} onclick={() => (editing = editing === app.id ? "" : app.id)}>
                {editing === app.id ? t.editDone : t.edit}
              </button>
            </div>
            {#if editing === app.id}
              <div class="fields">
                <label>{t.name}<input bind:value={app.name} maxlength="40" /></label>
                <label>{t.color}<input class="hue" type="range" min="0" max="359" bind:value={app.hue} /></label>
                {#if !app.view}
                  {#if !app.url}
                    <label class="wide">
                      {t.program}
                      <span class="row">
                        <input class="grow" bind:value={app.exe} spellcheck="false" />
                        <button onclick={() => browse(app)}>{t.browse}</button>
                      </span>
                    </label>
                    <label class="wide">{t.args}<input bind:value={app.args} spellcheck="false" /></label>
                  {/if}
                  {#if !app.icon}
                    <div class="wide">
                      <button onclick={() => ((settings.apps = settings.apps.filter(({ id }) => id !== app.id)), changed())}>
                        {t.remove}
                      </button>
                    </div>
                  {/if}
                {/if}
              </div>
            {/if}
          </li>
        {/each}
      </ul>
      {@render alert("apps")}
      <div><button onclick={addApp}>{t.addApp}</button></div>
    </section>

    <section>
      <div>
        <h2>Photos</h2>
        <p class="soft">{t.photosHelp}</p>
      </div>
      {#if settings.photos.length > 0}
        <ul>
          {#each settings.photos as folder, i (i)}
            <li class="row">
              <span class="grow folder">{folder}</span>
              <button onclick={() => (settings.photos.splice(i, 1), changed())}>{t.remove}</button>
            </li>
          {/each}
        </ul>
      {/if}
      <div><button onclick={async () => addFolder(await backend.pickFolder(t.addFolder))}>{t.addFolder}</button></div>
      <!-- A share that the dialog does not show. Saved once added. -->
      <form class="row" oninput={(event) => event.stopPropagation()} onsubmit={(event) => (event.preventDefault(), addFolder(folderPath))}>
        <input class="grow" aria-label={t.folderPath} placeholder={t.folderPath} bind:value={folderPath} spellcheck="false" />
        <button disabled={!folderPath.trim()}>{t.addPath}</button>
      </form>
      {@render alert("photos")}
    </section>

    <section>
      <div>
        <h2>YouTube</h2>
        <p class="soft">{t.youtubeHelp}</p>
      </div>
      <!-- Not one of the settings that are saved together. -->
      <form
        class="stack"
        oninput={(event) => event.stopPropagation()}
        onsubmit={(event) => (event.preventDefault(), void saveGoogle())}
      >
        <label>{t.clientId}<input bind:value={google.id} autocomplete="off" spellcheck="false" /></label>
        <label>
          {t.youtubeSecret}
          <input type="password" bind:value={google.secret} autocomplete="off" spellcheck="false" />
        </label>
        <div class="row">
          <button disabled={!google.id.trim() || !google.secret.trim()}>{t.youtubeSave}</button>
          {#if pc.youtube}<button type="button" onclick={forgetGoogle}>{t.youtubeForget}</button>{/if}
        </div>
        {#if googleError}<p class="alert" role="alert">{t.youtubeErrors[googleError]}</p>{/if}
        <p class="soft" role="status">{pc.youtube ? t.youtubeKept : pc.builtInYouTube ? t.youtubeBuiltIn : t.youtubeMissing} {t.youtubeKeptSafe}</p>
      </form>
    </section>

    <section>
      <h2>Twitch</h2>
      {#if pc.noBrowser}<p class="alert">{t.noBrowser}</p>{/if}
      <p class="soft">{pc.builtInTwitch ? t.twitchReady : t.twitchNeeded}</p>
      {#if pc.builtInTwitch}
        <label class="row">
          <input
            type="checkbox"
            bind:checked={ownTwitch}
            onchange={() => {
              if (!ownTwitch) settings.clientId = "";
            }}
          />{t.ownClientId}
        </label>
      {/if}
      {#if ownTwitch || !pc.builtInTwitch}
        <label>{t.clientId}<input bind:value={settings.clientId} maxlength="64" spellcheck="false" /></label>
        {@render alert("clientId")}
      {/if}
      <label class="row"><input type="checkbox" bind:checked={settings.chat} />{t.chat}</label>
    </section>

    <section>
      <h2>Jellyfin</h2>
      <label>
        {t.server}
        <span class="row">
          <input class="grow" type="url" bind:value={settings.server} oninput={() => (server = "")} spellcheck="false" />
          <button onclick={checkServer} disabled={!settings.server || server === "checking"}>{t.check}</button>
        </span>
      </label>
      {#if refused === "server"}
        {@render alert("server")}
      {:else if server}
        <p class={server === "unreachable" ? "alert" : ""} role="status">{t[server]}</p>
      {:else}
        <p class="soft">{t.serverHelp}</p>
      {/if}
    </section>

    <section>
      <h2>qBittorrent</h2>
      <!-- Not one of the settings that are saved together. -->
      <form
        class="stack"
        oninput={(event) => (event.stopPropagation(), torrentsError !== "busy" && (torrentsError = ""))}
        onsubmit={(event) => (event.preventDefault(), void connectTorrents())}
      >
        <label>
          {t.qbittorrentAddress}
          <input bind:value={torrents.address} placeholder="localhost:8080" maxlength="200" autocomplete="off" spellcheck="false" />
        </label>
        <div class="fields">
          <label>{t.qbittorrentUser}<input bind:value={torrents.user} maxlength="200" autocomplete="off" spellcheck="false" /></label>
          <label>
            {t.qbittorrentPassword}
            <input
              type="password"
              bind:value={torrents.password}
              placeholder={torrentsKept ? t.qbittorrentUnchanged : pc.qbittorrent.user ? t.qbittorrentAgain : ""}
              maxlength="200"
              autocomplete="off"
            />
          </label>
        </div>
        <div class="row">
          <button disabled={!torrents.address.trim() || torrentsError === "busy"}>{pc.qbittorrent.url ? t.qbittorrentCheck : t.qbittorrentConnect}</button>
          {#if pc.qbittorrent.url}<button type="button" onclick={forgetTorrents} disabled={torrentsError === "busy"}>{t.qbittorrentForget}</button>{/if}
        </div>
        {#if torrentsError === "busy"}
          <p role="status">{t.qbittorrentChecking}</p>
        {:else if torrentsError}
          <p class="alert" role="alert">{t.qbittorrentErrors[torrentsError]}</p>
        {:else}
          <p class="soft" role="status">{pc.qbittorrent.url ? t.qbittorrentReady(bare(pc.qbittorrent.url)) : t.qbittorrentHelp}</p>
        {/if}
      </form>
    </section>

    <section>
      <div>
        <h2>{groups.voice}</h2>
        <p class="soft">{t.assistantHelp}</p>
      </div>
      <label>
        {t.engine}
        <select bind:value={settings.assistant.engine}>
          {#each Object.entries(t.engines) as [id, name] (id)}<option value={id}>{name}</option>{/each}
        </select>
      </label>
      {#if settings.assistant.engine === "ollama"}
        <label>
          {t.model}
          <select value={other ? "other" : chosen(ollama, model)} onchange={(event) => chooseModel(event.currentTarget.value)}>
            {#each ollama as { id, gb } (id)}
              <option value={id}>{[id, t.modelNotes[id], gb && t.modelSize(gb)].filter(Boolean).join(" · ")}</option>
            {/each}
            <option value="other">{t.modelOther}</option>
          </select>
        </label>
        {#if other}
          <label>
            {t.modelName}
            <input bind:value={settings.assistant.model} placeholder={defaults.ollama} maxlength="128" spellcheck="false" />
          </label>
          <p class="soft">{t.modelNameHelp}</p>
        {/if}
        {#if refused === "model"}
          {@render alert("model")}
        {:else if downloading}
          <p role="status">{t.modelDownloading(percent)}</p>
          <p class="soft">{t.modelDownloadHelp}</p>
        {:else if models?.code}
          <p class="alert" role="alert">{models.code === "not_installed" ? t.ollamaErrors.not_installed : t.ollamaErrors.other}</p>
        {:else if models && absent(models, model)}
          <div class="row">
            <span class="grow">{t.modelMissing}</span>
            <button onclick={download}>{t.modelDownload}</button>
          </div>
        {/if}
        {#if downloadFailed}<p class="alert" role="alert">{t.modelFailed}</p>{/if}
      {:else if remote}
        <label>
          {t.model}
          <select value={remoteModel} onchange={(event) => (settings.assistant[`${remote}Model`] = event.currentTarget.value)}>
            {#each remoteModels as id (id)}<option value={id}>{[id, t.modelNotes[id]].filter(Boolean).join(" · ")}</option>{/each}
          </select>
        </label>
        <p>{t.notices[remote]}</p>
      {/if}
      {#each keyed as id (id)}
        <!-- Not one of the settings that are saved together. -->
        <form
          class="stack"
          oninput={(event) => event.stopPropagation()}
          onsubmit={(event) => (event.preventDefault(), void saveKey(id))}
        >
          <label>
            {t.keyNames[id]}
            <span class="row">
              <input class="grow" type="password" bind:value={typed[id]} autocomplete="off" spellcheck="false" />
              <button disabled={!typed[id].trim()}>{t.keySave}</button>
              {#if pc.keys[id]}<button type="button" onclick={() => forgetKey(id)}>{t.keyForget}</button>{/if}
            </span>
          </label>
          {#if keyErrors[id]}<p class="alert" role="alert">{t.keyErrors[keyErrors[id]]}</p>{/if}
          <p class="soft" role="status">{pc.keys[id] ? t.keyKept : t.keyMissing} {t.keyHelp}</p>
        </form>
      {/each}
      {#each pc.parts as { name, mb } (name)}
        <div class="stack">
          <div class="row">
            <span class="grow">{t.parts[name]}</span>
            {#if parts[name] !== "installed"}
              <button onclick={() => installPart(name)} disabled={installing !== undefined}>{t.partInstall(mb)}</button>
            {/if}
          </div>
          {#if installing === name}
            <p role="status">{t.partInstalling}</p>
          {:else if parts[name] === "installed"}
            <p class="soft" role="status">{t.partInstalled}</p>
          {:else if parts[name] === "failed"}
            <p class="alert" role="alert">{t.partFailed}</p>
          {/if}
        </div>
      {/each}
    </section>

    <section>
      <h2>{groups.remote}</h2>
      <div class="fields">
        <label>
          {t.keyboard}
          <select bind:value={settings.ui.keyboard}>
            {#each keyboardNames as id (id)}<option value={id}>{names[id] ?? id}</option>{/each}
          </select>
        </label>
      </div>
    </section>

    <section>
      <h2>{t.start}</h2>
      <!-- Not one of the settings that are saved together. -->
      <div class="stack" oninput={(event) => event.stopPropagation()}>
        <label class="row">
          <input
            type="checkbox"
            disabled={boots === "busy"}
            bind:checked={() => pc.boots || boots === "confirm", (on) => (on ? (boots = "confirm") : pc.boots ? void setBoots(false) : (boots = ""))}
          />{t.boots}
        </label>
        {#if boots === "confirm"}
          <p>{t.bootsConfirm}</p>
          <div class="row">
            <button onclick={() => (boots = "")}>{t.cancel}</button>
            <button onclick={() => setBoots(true)}>{t.bootsYes}</button>
          </div>
        {:else if boots !== "" && boots !== "busy"}
          <p class="alert" role="alert">{t.bootsErrors[boots]}</p>
        {:else}
          <p class="soft">{t.bootsHelp}</p>
        {/if}
      </div>
      <div class="stack">
        <strong>{t.startup}</strong>
        <p class="soft">{t.startupHelp}</p>
        {#if settings.startup.length > 0}
          <ul>
            {#each settings.startup as program, i (i)}
              <li class="row">
                <span class="grow path" title={program.exe}>{program.exe}</span>
                <input class="args" aria-label={t.args} placeholder={t.args} bind:value={program.args} spellcheck="false" />
                <button onclick={() => (settings.startup.splice(i, 1), changed())}>{t.remove}</button>
              </li>
            {/each}
          </ul>
        {/if}
        {@render alert("startup")}
        <div><button onclick={addStartup}>{t.addStartup}</button></div>
      </div>
    </section>

    {@render alert("file")}
    <footer class="row">
      <span class="grow soft">{messages.desktop.setup.version(pc.version)}</span>
      {#if pc.installed && onLinux()}<span class="soft">{t.removal}</span>{:else if pc.installed}<button onclick={() => (removal = "confirm")}>{t.uninstall}</button>{/if}
    </footer>
  </main>
{/if}

<style>
  .page {
    box-sizing: border-box;
    height: 100%;
    padding: 0 max(32px, 50% - 400px) 40px;
    overflow-y: auto;
    scrollbar-gutter: stable;
  }

  .alone {
    display: grid;
    align-content: center;
    gap: 16px;
    max-width: 560px;
    height: 100%;
    margin: 0 auto;
    padding: 0 32px;
  }

  header {
    position: sticky;
    z-index: 1;
    top: 0;
    display: flex;
    align-items: end;
    gap: 24px;
    padding: 28px 0 16px;
    border-bottom: 1px solid var(--line);
    background: var(--ground);
  }

  section {
    display: grid;
    gap: 12px;
    padding: 28px 0;
    border-bottom: 1px solid var(--line);
  }

  footer {
    padding-top: 20px;
  }

  ul {
    display: grid;
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    padding: 10px 14px;
    border-radius: 10px;
    background: oklch(1 0 0 / 0.05);
  }

  li strong {
    margin-right: 10px;
  }

  .swatch {
    width: 14px;
    height: 32px;
    border-radius: 4px;
    background: oklch(calc(var(--lit-l) + 0.15) var(--lit-c) var(--hue));
  }

  .arrow {
    width: 36px;
    padding: 0;
  }

  .fields {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: 14px 20px;
  }

  li .fields {
    padding: 16px 0 8px 26px;
  }

  .wide {
    grid-column: 1 / -1;
  }

  label:not(.row) {
    display: grid;
    gap: 4px;
    color: var(--ink-soft);
  }

  .hue {
    height: 36px;
    accent-color: oklch(0.65 0.17 var(--hue));
  }

  .path {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    direction: rtl;
    text-align: left;
  }

  .folder {
    overflow-wrap: anywhere;
  }

  li .args {
    width: 220px;
  }
</style>
