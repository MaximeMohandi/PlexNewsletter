<script>
  import Poster from './Poster.svelte'
  import Muted from './Muted.svelte'
  import { bytes, count, days } from './lib.js'
  let { board, act } = $props()

  let sort = $state('size')
  let all = $state(false)
  const sleeping = $derived(board.cards.filter((c) => c.group === 'sleeping' && !c.muted)
    .toSorted((a, b) => sort === 'size' ? (b.size ?? 0) - (a.size ?? 0) : a.since.localeCompare(b.since)))
  const visible = $derived(all ? sleeping : sleeping.slice(0, 18))
  const size = $derived(sleeping.reduce((n, c) => n + (c.size ?? 0), 0))
</script>

<h1 class="marquee">
  {#if sleeping.length}
    <span class="blue">{count(sleeping.length, 'média endormi', 'médias endormis')}</span>
    {#if size}<span>{bytes(size)}</span>{/if}
  {:else}Rien ne dort.{/if}
</h1>
<p class="quiet">Un inventaire : rien n'est supprimé.</p>

<div class="cols">
  <div>
    {#if sleeping.length}
      <section>
        <div class="row">
          <h2>Médias endormis</h2>
          <p>Jamais lancés par personne. Plus ils attendent, plus ils pâlissent.</p>
          <div class="sort" role="group" aria-label="Trier">
            <button class="btn" aria-pressed={sort === 'size'} onclick={() => (sort = 'size')}>Les plus lourds</button>
            <button class="btn" aria-pressed={sort === 'age'} onclick={() => (sort = 'age')}>Les plus anciens</button>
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
              <button class="link" onclick={() => act('mute', c)} aria-label="Masquer {c.title}">Masquer</button>
            </li>
          {/each}
        </ul>
        {#if sleeping.length > 18}
          <button class="btn more" onclick={() => (all = !all)}>{all ? 'Réduire' : `Afficher les ${sleeping.length}`}</button>
        {/if}
      </section>
    {/if}
    <Muted cards={board.cards.filter((c) => c.muted && c.group === 'sleeping')} {act} one="média masqué" many="médias masqués" />
  </div>

  <section>
    <h2>À vérifier</h2>
    <ul class="lines">
      <li><details><summary>{count(board.cleanup.orphans.length, 'dossier inconnu', 'dossiers inconnus')} de Radarr et Sonarr</summary>
        {#each board.cleanup.orphans as o}<p>{o}</p>{/each}</details></li>
      <li><details><summary>{count(board.cleanup.ghosts.length, 'fiche', 'fiches')} sans fichier ni suivi</summary>
        {#each board.cleanup.ghosts as g}<p>{g}</p>{/each}</details></li>
    </ul>
  </section>
</div>

<style>
  .cols { display: grid; grid-template-columns: minmax(0, 1fr); gap: 0 clamp(28px, 4vw, 60px); }
  @media (min-width: 1000px) { .cols { grid-template-columns: minmax(0, 1fr) 300px; } }
  .marquee span { display: block; }
  .marquee { margin-bottom: 14px; } .marquee + .quiet { margin-bottom: 36px; }

  .row { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 22px; margin-bottom: 20px; }
  .row h2, .row p { margin: 0; } .row p { color: var(--text-2); }
  .sort { display: flex; margin-top: 8px; }
  .sort button:first-child { border-radius: 5px 0 0 5px; } .sort button:last-child { border-radius: 0 5px 5px 0; margin-left: -1px; }
  .sort [aria-pressed='true'] { background: var(--blue); border-color: var(--blue); color: var(--ink); font-weight: 700; }

  .wall { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(104px, 1fr)); gap: 22px 14px; font-size: .88rem; line-height: 1.3; }
  @media (min-width: 720px) { .wall { grid-template-columns: repeat(auto-fill, minmax(128px, 1fr)); gap: 24px 16px; } }
  .wall li { min-width: 0; overflow-wrap: anywhere; }
  .wall :is(b, li > span) { display: block; }
  .wall b { margin-top: 8px; } .wall li > span { color: var(--text-2); }
  .art { display: block; position: relative; }
  .art :global(img) { filter: grayscale(var(--fade)) contrast(calc(1 - .45 * var(--fade))) brightness(calc(1 - .2 * var(--fade))); transition: filter .5s; }
  .art::after { content: ''; position: absolute; inset: 0; background: var(--blue); mix-blend-mode: soft-light; opacity: calc(.8 * var(--fade)); transition: opacity .5s; pointer-events: none; }
  li:is(:hover, :focus-within) .art :global(img) { filter: none; }
  li:is(:hover, :focus-within) .art::after { opacity: 0; }
  .more { margin-top: 24px; }
  summary { cursor: pointer; } details p { margin: 4px 0 0 18px; color: var(--text-2); overflow-wrap: anywhere; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
</style>
