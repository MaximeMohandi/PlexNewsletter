<script>
  import { onMount, tick } from 'svelte'
  import { api } from './lib.js'
  let { board, saved, close } = $props()

  const about = {
    radarr: ['Radarr', '7878', 'Settings > General'],
    sonarr: ['Sonarr', '8989', 'Settings > General'],
    seerr: ['Seerr', '5055', 'Paramètres > Général'],
    tautulli: ['Tautulli', '8181', 'Settings > Web Interface'],
  }
  let form = $state(null)
  let known = $state.raw({})
  let error = $state('')
  let note = $state('')
  let busy = $state(false)
  let tests = $state({})
  let clean = $state('')
  let title

  const dirty = $derived(form && JSON.stringify(form) !== clean)
  const live = $derived(Object.fromEntries((board?.services ?? []).map((s) => [s.name, s])))

  function fill(s) {
    known = Object.fromEntries(s.services.map((x) => [x.name, x.url]))
    form = { ...s, services: s.services.map((x) => ({ ...x, key: '' })), webhooks: s.webhooks.map((w) => ({ ...w, url: '' })) }
    clean = JSON.stringify(form)
  }
  function status(s) {
    const l = live[s.name]
    if (!s.hasKey || l?.unset) return ['todo', 'À brancher']
    return l?.error ? ['down', 'En panne'] : ['up', 'Branché']
  }
  async function save(e) {
    e.preventDefault()
    busy = true
    error = note = ''
    try {
      const res = await api('/api/settings', $state.snapshot(form))
      fill(res.settings)
      saved(res.board)
      const down = res.board.services.filter((s) => s.error && !s.unset).map((s) => about[s.name][0])
      note = down.length ? `Enregistré, mais ${down.join(', ')} ne répond pas.` : 'Enregistré.'
    } catch (e) {
      error = e.message
    }
    busy = false
  }
  async function test(w) {
    tests[w.id] = 'Envoi…'
    try {
      await api(`/api/webhooks/${w.id}/test`, {})
      tests[w.id] = 'Message envoyé'
    } catch (e) {
      tests[w.id] = e.message
    }
  }

  onMount(async () => {
    await tick()
    title.focus()
    try { fill(await api('/api/settings')) } catch (e) { error = e.message }
  })
</script>

<main>
  <div class="head">
    <h1 tabindex="-1" bind:this={title}>Réglages</h1>
    <button type="button" class="plain" onclick={close}>Retour à Système</button>
  </div>

  {#if form}
    <form onsubmit={save}>
      <section>
        <h2>Applications</h2>
        <div class="apps">
          {#each form.services as s (s.name)}
            {@const [state, text] = status(s)}
            {@const [name, port, where] = about[s.name]}
            <fieldset class={state}>
              <div class="paper">
                <legend>{name}</legend>
                {#if state === 'down'}<p class="why">{live[s.name].error}</p>{/if}
                <label>Adresse
                  <input type="url" bind:value={s.url} placeholder="http://192.168.1.10:{port}" spellcheck="false" />
                </label>
                <label>Clé API
                  <input type="password" bind:value={s.key} autocomplete="off" spellcheck="false"
                    placeholder={s.hasKey && s.url === known[s.name] ? 'Enregistrée, laisse vide pour la garder' : `Dans ${where}`} />
                </label>
              </div>
              <span class="stub"><span>{text}</span></span>
            </fieldset>
          {/each}
        </div>
      </section>

      <section>
        <h2>Discord</h2>
        <p class="hint">Chaque webhook reçoit les résumés. Pour en créer un : paramètres du salon, Intégrations, Webhooks.</p>
        {#each form.webhooks as w, i (w)}
          <div class="hook">
            <label>Nom <input bind:value={w.name} placeholder="Discord" /></label>
            <label class="wide">Webhook
              <input type="password" bind:value={w.url} autocomplete="off" spellcheck="false" required={!w.id}
                placeholder={w.id ? 'Enregistré, laisse vide pour le garder' : 'https://discord.com/api/webhooks/…'} />
            </label>
            {#if w.id}<button type="button" class="plain" onclick={() => test(w)}>Envoyer un test</button>{/if}
            <button type="button" class="plain" onclick={() => form.webhooks.splice(i, 1)}>Retirer</button>
            {#if tests[w.id]}<p role="status">{tests[w.id]}</p>{/if}
          </div>
        {/each}
        <button type="button" class="plain" onclick={() => form.webhooks.push({ id: '', name: '', url: '' })}>Ajouter un webhook</button>
      </section>

      <div class="two">
        <section>
          <h2>Résumés et délais</h2>
          <div class="grid">
            <label>Matin <input type="time" bind:value={form.morning} required /></label>
            <label>Soir <input type="time" bind:value={form.evening} required /></label>
            <label>Endormi après (jours) <input type="number" min="1" max="3650" bind:value={form.unwatchedDays} required /></label>
            <label>En retard après (jours) <input type="number" min="1" max="3650" bind:value={form.overdueDays} required /></label>
          </div>
        </section>

        <section>
          <h2>Boutons du dashboard</h2>
          <label class="choice"><input type="radio" name="mode" value={true} bind:group={form.dryRun} />
            <span><b>Simulation</b>Les actions sont notées dans le journal, rien n'est transmis.</span></label>
          <label class="choice"><input type="radio" name="mode" value={false} bind:group={form.dryRun} />
            <span><b>Réel</b>Approuver, refuser et chercher agissent sur Seerr, Radarr et Sonarr. Toute personne sur ton réseau peut s'en servir.</span></label>
        </section>
      </div>

      <div class="save">
        <button disabled={busy || !dirty}>{busy ? 'Vérification…' : 'Enregistrer'}</button>
        <p role="status" class={{ error }}>{error || (dirty && !busy ? 'Modifications non enregistrées' : note)}</p>
      </div>
    </form>
  {:else}
    <p role="status">{error || 'Ouverture…'}</p>
  {/if}
</main>

<style>
  main { max-width: 1360px; margin: 0 auto; padding: 0 clamp(16px, 4vw, 56px); }
  @media (max-width: 860px) { main { padding-bottom: var(--nav); } }
  .head { display: flex; flex-wrap: wrap; align-items: end; justify-content: space-between; gap: 16px; margin: clamp(28px, 5vw, 60px) 0 clamp(32px, 4vw, 52px); }
  h1 { font: 900 clamp(3.1rem, 9.4vw, 6.4rem)/.86 var(--display); margin: 0; outline: none !important; }
  h2 { font: 800 2.1rem/1 var(--display); margin: 0 0 18px; }
  section { margin-bottom: clamp(40px, 5vw, 64px); min-width: 0; }
  .hint { color: var(--text-2); margin: 0 0 16px; }

  .apps { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 420px), 1fr)); gap: 18px; }
  fieldset { --paper: var(--mint); --notch: 9px; border: 0; margin: 0; padding: 0; min-width: 0; display: flex; color: var(--ink); }
  .down { --paper: var(--orange); } .todo { --paper: var(--pink); }
  .paper, .stub { background: var(--paper); }
  .paper {
    flex: 1; min-width: 0; padding: 18px 22px 20px 20px; border-radius: 5px 0 0 5px;
    mask: radial-gradient(circle at 100% 0, #0000 var(--notch), #000 calc(var(--notch) + .5px)) top / 100% 51% no-repeat,
          radial-gradient(circle at 100% 100%, #0000 var(--notch), #000 calc(var(--notch) + .5px)) bottom / 100% 51% no-repeat;
  }
  .stub {
    position: relative; flex: 0 0 65px; margin-left: -1px; display: grid; place-items: center; border-radius: 0 5px 5px 0;
    mask: radial-gradient(circle at 0 0, #0000 var(--notch), #000 calc(var(--notch) + .5px)) top / 100% 51% no-repeat,
          radial-gradient(circle at 0 100%, #0000 var(--notch), #000 calc(var(--notch) + .5px)) bottom / 100% 51% no-repeat;
  }
  .stub::before { content: ''; position: absolute; left: 0; top: 14px; bottom: 14px; border-left: 2px dashed rgb(16 33 43 / .45); }
  .stub span { writing-mode: vertical-rl; rotate: 180deg; font: 800 1.5rem/1 var(--display); }
  legend { font: 800 1.9rem/1 var(--display); padding: 0; }
  .why { margin: 6px 0 0; font-weight: 700; font-size: .9rem; }

  label { display: block; font-weight: 600; font-size: .9rem; }
  .paper label { margin-top: 14px; }
  input:not([type='radio']) {
    display: block; width: 100%; font: inherit; font-size: 1rem; font-weight: 400; padding: 9px 11px; margin-top: 5px;
    border: 1px solid var(--line); border-radius: 4px; background: var(--ink-2); color: var(--text);
  }
  .paper input:not([type='radio']) { background: #fff; color: var(--ink); border: 2px solid var(--ink); color-scheme: light; }
  .paper input::placeholder { color: #55656d; } input::placeholder { color: var(--text-2); }

  .hook { display: flex; flex-wrap: wrap; align-items: end; gap: 12px 14px; padding: 0 0 18px; }
  .hook label { flex: 0 1 200px; } .hook .wide { flex: 1 1 320px; }
  .hook p { flex-basis: 100%; margin: 0; color: var(--mint); font-size: .9rem; }
  .plain { background: none; color: var(--text); border: 1px solid var(--line); border-radius: 5px; padding: 10px 14px; cursor: pointer; font-size: .9rem; }
  .plain:hover { border-color: var(--text-2); }

  .two { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 380px), 1fr)); gap: 0 clamp(28px, 4vw, 60px); }
  .grid { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; align-items: end; }
  .choice { display: flex; gap: 12px; padding: 12px 0; border-top: 1px solid var(--line); cursor: pointer; font-weight: 400; font-size: 1rem; }
  .choice input { flex: none; width: 20px; height: 20px; margin: 2px 0 0; accent-color: var(--mint); }
  .choice span { color: var(--text-2); } .choice b { display: block; color: var(--text); }

  .save { position: sticky; bottom: var(--nav); display: flex; flex-wrap: wrap; align-items: center; gap: 10px 20px; padding: 16px 0; background: var(--ink); border-top: 1px solid var(--line); }
  .save button { background: var(--mint); color: var(--ink); border: 0; border-radius: 5px; padding: 11px 24px; font: 800 1.4rem/1 var(--display); cursor: pointer; }
  .save button:disabled { opacity: .45; cursor: default; }
  .save p { margin: 0; color: var(--text-2); } .save .error { color: var(--orange); font-weight: 700; }
</style>
