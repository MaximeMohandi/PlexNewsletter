<script>
  import { onMount } from 'svelte'
  import Ticket from './Ticket.svelte'
  import Poster from './Poster.svelte'
  import { api, bytes, count, day, days, moment, segments, since } from './lib.js'

  let board = $state.raw(null)
  let logged = $state(null)
  let password = $state('')
  let error = $state('')
  let refreshing = $state(false)
  let sort = $state('size')
  let allSleeping = $state(false)
  let showMuted = $state(false)
  let tearing = 0

  const names = { radarr: 'Radarr', sonarr: 'Sonarr', seerr: 'Seerr', tautulli: 'Tautulli' }
  const active = $derived(board?.cards.filter((c) => !c.muted) ?? [])
  const group = (g) => active.filter((c) => c.group === g)
  const pending = $derived(group('pending'))
  const overdue = $derived(group('overdue'))
  const enroute = $derived(group('enroute'))
  const muted = $derived(board?.cards.filter((c) => c.muted) ?? [])
  const sleeping = $derived(group('sleeping').toSorted((a, b) => sort === 'size' ? (b.size ?? 0) - (a.size ?? 0) : a.since.localeCompare(b.since)))
  const visible = $derived(allSleeping ? sleeping : sleeping.slice(0, 16))
  const troubles = $derived(board?.services.filter((s) => s.error) ?? [])
  const reading = $derived(board?.services.some((s) => !s.at && !s.error))
  const week = $derived(Object.entries(Object.groupBy(board?.additions ?? [], (a) => day(a.at, board.now))))
  const sleepingSize = $derived(sleeping.reduce((n, c) => n + (c.size ?? 0), 0))
  const disk = $derived.by(() => {
    const s = board?.storage
    if (!s?.total) return null
    return [
      ['Films', s.movies, 'films'], ['Séries', s.series, 'series'],
      ['Autres fichiers', Math.max(0, s.total - s.free - s.movies - s.series), 'other'], ['Libre', s.free, 'free'],
    ].map(([name, size, id]) => ({ name, size, id, part: (100 * size) / s.total }))
  })

  async function guard(f) {
    try {
      error = ''
      return await f()
    } catch (e) {
      if (e.status === 401 && logged) logged = false
      else error = e.message
    }
  }
  async function load() {
    if (tearing || document.hidden) return
    try {
      const b = await api('/api/board')
      if (!tearing) board = b
      logged = true
    } catch (e) {
      if (e.status === 401) logged = false
      else error = e.message
    }
  }
  const login = (e) => {
    e.preventDefault()
    guard(async () => {
      await api('/api/login', { password })
      password = ''
      await load()
    })
  }
  const refresh = () => {
    refreshing = true
    return guard(async () => (board = await api('/api/refresh', {}))).finally(() => (refreshing = false))
  }
  const act = (action, card) => guard(async () => {
    const res = await api('/api/act', { action, key: card.key })
    if (action.endsWith('mute')) return void (board = res.board)
    tearing++
    return { simulated: res.simulated, done: () => { tearing--; board = res.board } }
  })

  onMount(() => {
    load()
    const poll = () => (reading ? 3000 : 60000)
    let timer = setTimeout(function next() { load(); timer = setTimeout(next, poll()) }, 3000)
    document.addEventListener('visibilitychange', load)
    return () => { clearTimeout(timer); document.removeEventListener('visibilitychange', load) }
  })
</script>

{#if logged === false}
  <main class="door">
    <form onsubmit={login}>
      <div class="entry">
        <h1>MediaHub</h1>
        <label for="password">Mot de passe</label>
        <input id="password" type="password" autocomplete="current-password" bind:value={password} required />
        <p role="alert">{error}</p>
      </div>
      <button><span>Entrer</span></button>
    </form>
  </main>
{:else if board}
  <header>
    <strong>MediaHub</strong>
    <ul>
      {#each board.services as s (s.name)}
        <li class={{ bad: s.error }}><a href={s.url} target="_blank" rel="noreferrer">{names[s.name]}</a>{s.error ? ' en panne' : ''}</li>
      {/each}
    </ul>
    {#if board.dryRun}<span class="mode">Simulation : tes applications ne sont pas modifiées</span>{/if}
    <button onclick={refresh} disabled={refreshing}>{refreshing ? 'Lecture…' : 'Actualiser'}</button>
  </header>

  <main>
    <h1 class="marquee">
      {#if reading}
        Lecture de tes applications…
      {:else if pending.length + overdue.length + sleeping.length === 0}
        {troubles.length ? 'Il me manque des applications pour te répondre.' : "Rien ne t'attend. Bon film."}
      {:else}
        {#if pending.length}<a class="pink" href="#pending">{count(pending.length, 'demande', 'demandes')} à valider</a>{/if}
        {#if overdue.length}<a class="orange" href="#overdue">{overdue.length} en retard</a>{/if}
        {#if sleeping.length}<a class="blue" href="#sleeping">{count(sleeping.length, 'média endormi', 'médias endormis')}</a>{/if}
      {/if}
    </h1>

    {#if error}<p class="alert" role="alert">{error}</p>{/if}
    {#each troubles as s (s.name)}
      <p class="alert"><b>{names[s.name]}</b> : {s.error}. {s.at ? `Données du ${moment(s.at)}.` : `Vérifie ${s.name.toUpperCase()}_URL et ${s.name.toUpperCase()}_API_KEY.`}</p>
    {/each}

    {#if pending.length}
      <section id="pending">
        <h2>À valider</h2>
        <div class="tickets">{#each pending as card (card.key)}<Ticket {card} now={board.now} {act} />{/each}</div>
      </section>
    {/if}

    {#if overdue.length}
      <section id="overdue">
        <h2>En retard</h2>
        <div class="tickets">{#each overdue as card (card.key)}<Ticket {card} now={board.now} {act} />{/each}</div>
      </section>
    {/if}

    <section>
      <h2>Arrivés cette semaine</h2>
      {#if week.length}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <div class="reel" tabindex="0" role="region" aria-label="Ajouts des sept derniers jours">
          {#each week as [label, items] (label)}
            <div class="day">
              <h3>{label}</h3>
              <div>
                {#each items as a}
                  <a href={a.link} target="_blank" rel="noreferrer">
                    <Poster src={a.poster} title={a.title} />
                    <b>{a.title}</b><span>{a.episodes || a.year}</span>
                  </a>
                {/each}
              </div>
            </div>
          {/each}
        </div>
      {:else}<p class="quiet">Aucun ajout depuis sept jours.</p>{/if}
      {#if enroute.length}
        <p class="enroute"><b>En route :</b>{' '}
          {#each enroute as c, i (c.key)}{i ? ', ' : ''}<a href={c.link} target="_blank" rel="noreferrer">{c.title}</a> ({c.reason.toLowerCase()}){/each}.
        </p>
      {/if}
    </section>

    {#if sleeping.length}
      <section id="sleeping">
        <div class="row">
          <h2>Médias endormis</h2>
          <p>Jamais lancés par personne. Plus ils attendent, plus ils pâlissent.</p>
          <div class="sort" role="group" aria-label="Trier">
            <button aria-pressed={sort === 'size'} onclick={() => (sort = 'size')}>Les plus lourds</button>
            <button aria-pressed={sort === 'age'} onclick={() => (sort = 'age')}>Les plus anciens</button>
          </div>
        </div>
        <ul class="wall">
          {#each visible as c (c.key)}
            <li style:--fade={Math.min(1, days(c.since, board.now) / 365)}>
              <svelte:element this={c.link ? 'a' : 'div'} class="art" href={c.link} target={c.link && '_blank'} rel={c.link && 'noreferrer'}>
                <Poster src={c.poster} title={c.title} /><span class="sr">Ouvrir {c.title}</span>
              </svelte:element>
              <b>{c.title}</b>
              <span>{count(days(c.since, board.now), 'jour', 'jours')}{c.size ? `, ${bytes(c.size)}` : ''}</span>
              <button onclick={() => act('mute', c)} aria-label="Masquer {c.title}">Masquer</button>
            </li>
          {/each}
        </ul>
        {#if sleeping.length > 16}
          <button class="more" onclick={() => (allSleeping = !allSleeping)}>{allSleeping ? 'Réduire' : `Afficher les ${sleeping.length}`}</button>
        {/if}
      </section>
    {/if}

    <div class="split">
      <section>
        <h2>Prochain résumé Discord</h2>
        <p class="quiet">{moment(board.nextDigest)}{board.weekly ? ', avec le point de la semaine' : ''}.
          {#if !board.discord}Aucun webhook configuré : il ne sera pas envoyé.{/if}</p>
        {#if board.preview.length}
          <div class="discord">
            {#each board.preview as s (s.title)}
              <div>
                <h3>{s.title}</h3>
                {#each s.lines as line}<p>{#each segments(line) as t}{#if t.bold}<b>{t.text}</b>{:else}{t.text}{/if}{/each}</p>{/each}
                {#if s.more}<p>{count(s.more, 'autre', 'autres')} dans le dashboard</p>{/if}
              </div>
            {/each}
          </div>
        {:else}<p class="quiet">Rien à annoncer pour l'instant, donc aucun message.</p>{/if}
      </section>

      <section>
        <h2>Stockage</h2>
        {#if disk}
          <p class="room"><b>{bytes(board.storage.free)}</b> libres sur {bytes(board.storage.total)}</p>
          <div class="bar" aria-hidden="true">
            {#each disk as d (d.id)}{#if d.part > 0.3}<i class={d.id} style:flex-grow={d.part} title="{d.name} : {bytes(d.size)}"></i>{/if}{/each}
          </div>
          <dl>{#each disk as d (d.id)}<div><dt><i class={d.id}></i>{d.name}</dt><dd>{bytes(d.size)}</dd></div>{/each}</dl>
        {:else}<p class="quiet">Radarr et Sonarr n'ont pas encore donné la taille du NAS.</p>{/if}

        <h2 class="second">Ménage possible</h2>
        <p class="quiet">Un inventaire, rien n'est supprimé.</p>
        <ul class="cleanup">
          <li>{count(sleeping.length, 'média endormi', 'médias endormis')}{sleepingSize ? `, soit ${bytes(sleepingSize)}` : ''}</li>
          <li><details><summary>{count(board.cleanup.orphans.length, 'dossier inconnu', 'dossiers inconnus')} de Radarr et Sonarr</summary>
            {#each board.cleanup.orphans as o}<p>{o}</p>{/each}</details></li>
          <li><details><summary>{count(board.cleanup.ghosts.length, 'fiche', 'fiches')} sans fichier ni suivi</summary>
            {#each board.cleanup.ghosts as g}<p>{g}</p>{/each}</details></li>
        </ul>
      </section>

      <section>
        <h2>Journal</h2>
        {#if board.journal.length}
          <ol class="journal">
            {#each board.journal.slice(0, 12) as j}
              <li class={{ bad: j.failed }}><time datetime={j.at}>{moment(j.at)}</time><span>{j.text}{#if j.simulated}<em>{' (simulé)'}</em>{/if}</span></li>
            {/each}
          </ol>
        {:else}<p class="quiet">Tes actions et les résumés envoyés s'afficheront ici.</p>{/if}
        {#if muted.length}
          <button class="more" onclick={() => (showMuted = !showMuted)}>{showMuted ? 'Fermer' : `Voir ${count(muted.length, 'alerte masquée', 'alertes masquées')}`}</button>
          {#if showMuted}
            <ul class="cleanup">{#each muted as c (c.key)}<li>{c.title} <button class="link" onclick={() => act('unmute', c)}>Réafficher</button></li>{/each}</ul>
          {/if}
        {/if}
      </section>
    </div>
  </main>
{:else}
  <main class="door"><p role="status">{error || 'Ouverture…'}</p></main>
{/if}

<style>
  header, main:not(.door) { max-width: 1360px; margin: 0 auto; padding: 0 clamp(16px, 4vw, 56px); }
  header { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 24px; padding-top: 20px; font-size: .9rem; }
  header strong { font: 900 1.5rem/1 var(--display); }
  header ul { display: flex; flex-wrap: wrap; gap: 0 18px; list-style: none; margin: 0; padding: 0; color: var(--text-2); }
  header a { color: inherit; text-underline-offset: 3px; text-decoration-color: var(--line); }
  header a:hover { color: var(--text); }
  .bad { color: var(--orange) !important; font-weight: 700; }
  .mode { color: var(--mint); }
  header > button { margin-left: auto; }
  header > button, .more, .sort button {
    background: none; color: var(--text); border: 1px solid var(--line); border-radius: 5px; padding: 8px 14px; cursor: pointer; font-size: .9rem;
  }
  :is(header > button, .more, .sort button):hover { border-color: var(--text-2); }

  .marquee { font: 900 clamp(3.1rem, 9.4vw, 8.4rem)/.86 var(--display); margin: clamp(32px, 6vw, 72px) 0 clamp(40px, 6vw, 80px); letter-spacing: -.012em; text-wrap: balance; }
  .marquee a { display: block; width: fit-content; text-decoration: none; }
  .marquee a:hover { text-decoration: underline; text-decoration-thickness: .05em; text-underline-offset: .08em; }
  .pink { color: var(--pink); } .orange { color: var(--orange); } .blue { color: var(--blue); }

  section { margin-bottom: clamp(48px, 6vw, 84px); scroll-margin-top: 24px; min-width: 0; }
  h2 { font: 800 2.1rem/1 var(--display); margin: 0 0 18px; }
  .quiet { color: var(--text-2); margin: 0 0 14px; }
  .alert { border: 1px solid var(--orange); border-radius: 5px; padding: 12px 16px; margin: 0 0 14px; }
  .alert:last-of-type { margin-bottom: 40px; }

  .tickets { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 370px), 1fr)); gap: 18px; }

  .reel { display: flex; gap: 32px; overflow-x: auto; padding-bottom: 14px; scrollbar-color: var(--line) transparent; }
  .day h3 { font-size: .9rem; font-weight: 600; color: var(--mint); margin: 0 0 10px; white-space: nowrap; }
  .day h3::first-letter { text-transform: uppercase; }
  .day > div { display: flex; gap: 12px; }
  .day a { width: 124px; color: inherit; text-decoration: none; font-size: .88rem; line-height: 1.3; }
  .day :is(b, span), .wall :is(b, span) { display: block; }
  .day b, .wall b { margin-top: 8px; }
  .day span, .wall li > span { color: var(--text-2); }
  .day a:hover b { text-decoration: underline; }
  .enroute { color: var(--text-2); margin: 18px 0 0; max-width: 75ch; }
  .enroute a { color: var(--text); } .enroute b { color: var(--text); }

  .row { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 22px; margin-bottom: 20px; }
  .row h2, .row p { margin: 0; } .row p { color: var(--text-2); }
  .sort { margin-left: auto; display: flex; }
  .sort button:first-child { border-radius: 5px 0 0 5px; } .sort button:last-child { border-radius: 0 5px 5px 0; margin-left: -1px; }
  .sort [aria-pressed='true'] { background: var(--blue); border-color: var(--blue); color: var(--ink); font-weight: 700; }
  .wall { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(128px, 1fr)); gap: 24px 16px; font-size: .88rem; line-height: 1.3; }
  .wall li { min-width: 0; overflow-wrap: anywhere; }
  .art { display: block; position: relative; }
  .art :global(img) { filter: grayscale(var(--fade)) contrast(calc(1 - .45 * var(--fade))) brightness(calc(1 - .2 * var(--fade))); transition: filter .5s; }
  .art::after { content: ''; position: absolute; inset: 0; background: var(--blue); mix-blend-mode: soft-light; opacity: calc(.8 * var(--fade)); transition: opacity .5s; pointer-events: none; }
  li:is(:hover, :focus-within) .art :global(img) { filter: none; }
  li:is(:hover, :focus-within) .art::after { opacity: 0; }
  .wall button, .link { background: none; border: 0; padding: 5px 0; color: var(--text-2); font-size: .84rem; cursor: pointer; text-decoration: underline; text-underline-offset: 3px; }
  :is(.wall button, .link):hover { color: var(--text); }
  .more { margin-top: 24px; }

  .split { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 320px), 1fr)); gap: 0 clamp(28px, 4vw, 60px); border-top: 1px solid var(--line); padding-top: 48px; }
  .discord { background: var(--ink-2); border-radius: 8px; padding: 18px 20px; font-size: .92rem; }
  .discord h3 { margin: 0 0 4px; font-size: .95rem; } .discord p { margin: 0; color: var(--text-2); } .discord b { color: var(--text); }
  .discord > div + div { margin-top: 16px; }
  .room b { font: 900 2.6rem/1 var(--display); } .room { margin: 0 0 14px; }
  .bar { display: flex; gap: 2px; height: 22px; border-radius: 4px; overflow: hidden; }
  .bar i { flex: 0 1 0; }
  .films { background: var(--films); } .series { background: var(--series); } .other { background: var(--other); } .free { background: var(--ink-2); }
  dl { margin: 12px 0 0; font-size: .92rem; } dl div { display: flex; justify-content: space-between; padding: 3px 0; }
  dt i { display: inline-block; width: 11px; height: 11px; border-radius: 2px; margin-right: 9px; } dt i.free { outline: 1px solid var(--other); outline-offset: -1px; }
  dd { margin: 0; }
  .second { margin-top: 44px; }
  .cleanup { list-style: none; margin: 0; padding: 0; } .cleanup li { padding: 9px 0; border-top: 1px solid var(--line); }
  summary { cursor: pointer; } details p { margin: 4px 0 0 18px; color: var(--text-2); overflow-wrap: anywhere; }
  .journal { list-style: none; margin: 0; padding: 0; font-size: .92rem; } .journal li { display: flex; gap: 14px; padding: 7px 0; }
  time { color: var(--text-2); white-space: nowrap; font-variant-numeric: tabular-nums; } em { font-style: normal; color: var(--mint); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }

  .door { min-height: 100dvh; display: grid; place-items: center; padding: 20px; }
  .door form { display: flex; color: var(--ink); width: min(100%, 460px); }
  .entry { flex: 1; min-width: 0; background: var(--pink); padding: 28px; border-radius: 6px 0 0 6px; }
  .entry h1 { font: 900 clamp(3rem, 14vw, 4.4rem)/.9 var(--display); margin: 0 0 28px; }
  .entry label { font-weight: 700; font-size: .9rem; }
  .entry input { width: 100%; font: inherit; padding: 10px 12px; margin-top: 6px; border: 2px solid var(--ink); border-radius: 4px; background: #fff; color: var(--ink); }
  .entry p { margin: 8px 0 0; min-height: 1.5em; font-weight: 700; font-size: .9rem; }
  .door form > button { flex: 0 0 82px; border: 0; border-left: 2px dashed rgb(16 33 43 / .45); background: var(--pink); color: inherit; cursor: pointer; border-radius: 0 6px 6px 0; transform-origin: 0 100%; transition: transform .25s; }
  .door form > button:hover { transform: rotate(3deg) translateX(2px); }
  .door form span { writing-mode: vertical-rl; rotate: 180deg; font: 900 2rem/1 var(--display); }
</style>
