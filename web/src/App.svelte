<script>
  import { onMount } from 'svelte'
  import Arrivals from './Arrivals.svelte'
  import Cleanup from './Cleanup.svelte'
  import Settings from './Settings.svelte'
  import System from './System.svelte'
  import Todo from './Todo.svelte'
  import { api, moment, names } from './lib.js'

  const views = [['traiter', 'À traiter'], ['arrivees', 'Arrivées'], ['menage', 'Ménage'], ['systeme', 'Système']]
  // Les ancres internes d'une vue (#overdue…) ne changent pas de vue : null.
  const target = () => {
    const id = location.hash.slice(1)
    return !id ? 'traiter' : id === 'reglages' || views.some(([v]) => v === id) ? id : null
  }

  let board = $state.raw(null)
  let view = $state(target() ?? 'traiter')
  let error = $state('')
  let refreshing = $state(false)
  let tearing = 0

  const waiting = $derived(board?.cards.filter((c) => !c.muted && (c.group === 'pending' || c.group === 'overdue')).length ?? 0)
  const troubles = $derived(board?.services.filter((s) => s.error && !s.unset) ?? [])
  const reading = $derived(board?.services.some((s) => !s.at && !s.error))

  async function guard(f) {
    try {
      error = ''
      return await f()
    } catch (e) {
      error = e.message
    }
  }
  async function load() {
    if (tearing || document.hidden) return
    try {
      const b = await api('/api/board')
      if (!tearing) board = b
      error = ''
    } catch (e) {
      error = e.message
    }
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
    const route = () => {
      const next = target()
      if (!next || next === view) return
      view = next
      scrollTo({ top: 0, behavior: 'instant' })
    }
    addEventListener('hashchange', route)
    const poll = () => (reading ? 3000 : 60000)
    let timer = setTimeout(function next() { load(); timer = setTimeout(next, poll()) }, 3000)
    document.addEventListener('visibilitychange', load)
    return () => { clearTimeout(timer); removeEventListener('hashchange', route); document.removeEventListener('visibilitychange', load) }
  })
</script>

{#if board}
  <header>
    <strong>MediaHub</strong>
    <nav aria-label="Vues">
      {#each views as [id, label] (id)}
        <a href="#{id}" aria-current={view === id || (id === 'systeme' && view === 'reglages') ? 'page' : undefined}>
          {label}
          {#if id === 'traiter' && waiting}<span class="badge">{waiting}</span>{/if}
          {#if id === 'systeme' && troubles.length}<span class="badge" aria-label="{troubles.length} en panne">!</span>{/if}
        </a>
      {/each}
    </nav>
    <div class="tools">
      {#if board.dryRun}<a class="mode" href="#reglages">Simulation</a>{/if}
      {#if view !== 'reglages'}<button class="btn" onclick={refresh} disabled={refreshing}>{refreshing ? 'Lecture…' : 'Actualiser'}</button>{/if}
    </div>
  </header>

  {#if view === 'reglages'}
    <Settings {board} saved={(b) => (board = b)} close={() => (location.hash = 'systeme')} />
  {:else}
    <main>
      {#if error}<p class="alert" role="alert">{error}</p>{/if}
      {#each troubles as s (s.name)}
        <p class="alert"><b>{names[s.name]}</b> : {s.error}. {s.at ? `Données du ${moment(s.at)}.` : ''} <a href="#reglages">Vérifier les réglages</a></p>
      {/each}

      {#if view === 'traiter'}<Todo {board} {act} {reading} />
      {:else if view === 'arrivees'}<Arrivals {board} />
      {:else if view === 'menage'}<Cleanup {board} {act} />
      {:else}<System {board} />{/if}
    </main>
  {/if}
{:else}
  <main class="door"><p role="status">{error || 'Ouverture…'}</p></main>
{/if}

<style>
  header, main:not(.door) { max-width: 1360px; margin: 0 auto; padding: 0 clamp(16px, 4vw, 56px); }
  header { display: flex; align-items: center; gap: 12px 32px; padding-top: 20px; font-size: .9rem; }
  strong { font: 900 1.5rem/1 var(--display); }
  .tools { margin-left: auto; display: flex; align-items: center; gap: 16px; }
  .mode { color: var(--mint); text-underline-offset: 3px; }
  .alert { border: 1px solid var(--orange); border-radius: 5px; padding: 12px 16px; margin: 20px 0 0; overflow-wrap: anywhere; }
  .alert a { color: var(--text); text-underline-offset: 3px; }

  nav { display: flex; gap: 6px; }
  nav a { display: flex; align-items: center; gap: 8px; padding: 9px 14px; border-radius: 5px; color: var(--text-2); text-decoration: none; font: 800 1.25rem/1 var(--display); }
  nav a:hover { color: var(--text); }
  nav [aria-current] { background: var(--text); color: var(--ink) !important; }
  .badge { min-width: 22px; padding: 3px 6px; border-radius: 11px; background: var(--orange); color: var(--ink); font: 700 .78rem/1.2 'Schibsted Grotesk Variable', sans-serif; text-align: center; }

  @media (max-width: 860px) {
    nav {
      position: fixed; z-index: 2; inset: auto 0 0; gap: 0; height: var(--nav); padding: 6px 6px calc(6px + env(safe-area-inset-bottom));
      background: var(--ink); border-top: 1px solid var(--line);
    }
    nav a { flex: 1; position: relative; justify-content: center; padding: 0 4px; font-size: 1.15rem; }
    .badge { position: absolute; top: -2px; right: 4px; }
    main { padding-bottom: var(--nav) !important; }
  }

  .door { min-height: 100dvh; display: grid; place-items: center; padding: 20px; }
</style>
