<script>
  import Poster from './Poster.svelte'
  import { count, day } from './lib.js'
  let { board } = $props()

  const enroute = $derived(board.cards.filter((c) => c.group === 'enroute' && !c.muted))
  const week = $derived(Object.entries(Object.groupBy(board.additions, (a) => day(a.at, board.now))))
</script>

<h1 class="marquee">
  {#if board.additions.length}<a class="mint" href="#arrived">{count(board.additions.length, 'ajout', 'ajouts')} cette semaine</a>{/if}
  {#if enroute.length}<a class="blue" href="#enroute">{enroute.length} en route</a>{/if}
  {#if !board.additions.length && !enroute.length}Rien en vue.{/if}
</h1>

{#if enroute.length}
  <section id="enroute">
    <h2>En route</h2>
    <ul class="coming">
      {#each enroute as c (c.key)}
        <li>
          <a href={c.link} target="_blank" rel="noreferrer">
            <div class="thumb"><Poster src={c.poster} title="" /></div>
            <div><b>{c.title}</b><span>{c.reason}</span>{#if c.by}<span>Pour {c.by}</span>{/if}</div>
          </a>
        </li>
      {/each}
    </ul>
  </section>
{/if}

<section id="arrived">
  <h2>Arrivés cette semaine</h2>
  {#if week.length}
    <div class="week">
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
</section>

<style>
  section a { color: inherit; text-decoration: none; }
  section a:hover b { text-decoration: underline; }
  b, span { display: block; overflow-wrap: anywhere; }
  span { color: var(--text-2); }

  .coming { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); gap: 0 28px; }
  .coming li { border-top: 1px solid var(--line); }
  .coming a { display: flex; align-items: center; gap: 14px; padding: 10px 0; font-size: .92rem; line-height: 1.35; }
  .thumb { flex: 0 0 44px; }

  .week { display: flex; flex-wrap: wrap; gap: 32px; }
  .day { min-width: 0; }
  h3 { font-size: .9rem; font-weight: 600; color: var(--mint); margin: 0 0 10px; }
  h3::first-letter { text-transform: uppercase; }
  .day > div { display: flex; flex-wrap: wrap; gap: 18px 12px; }
  .day a { width: 124px; font-size: .88rem; line-height: 1.3; }
  .day b { margin-top: 8px; }
  @media (max-width: 720px) {
    .day { width: 100%; }
    .day > div { display: grid; grid-template-columns: repeat(auto-fill, minmax(100px, 1fr)); }
    .day a { width: auto; min-width: 0; }
  }
</style>
