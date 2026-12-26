<script>
  import { bytes, count, moment, names, segments } from './lib.js'
  let { board } = $props()

  const down = $derived(board.services.filter((s) => s.error && !s.unset))
  const unset = $derived(board.services.filter((s) => s.unset))
  const disk = $derived.by(() => {
    const s = board.storage
    if (!s.total) return null
    return [
      ['Films', s.movies, 'films'], ['Séries', s.series, 'series'],
      ['Autres fichiers', Math.max(0, s.total - s.free - s.movies - s.series), 'other'], ['Libre', s.free, 'free'],
    ].map(([name, size, id]) => ({ name, size, id, part: (100 * size) / s.total }))
  })
</script>

<h1 class="marquee">
  {#if down.length}<span class="orange">{down.map((s) => names[s.name]).join(', ')} en panne</span>
  {:else if unset.length}<a class="pink" href="#reglages">{count(unset.length, 'application', 'applications')} à brancher</a>
  {:else}<span class="mint">Tout répond.</span>{/if}
</h1>

<div class="split">
  <section>
    <h2>Applications</h2>
    <ul class="lines">
      {#each board.services as s (s.name)}
        <li class="app">
          {#if s.unset}<span>{names[s.name]}</span><a href="#reglages">À brancher</a>
          {:else}<a href={s.url} target="_blank" rel="noreferrer">{names[s.name]}</a>
            <span class={{ bad: s.error }}>{s.error ? 'En panne' : s.at ? `Lu ${moment(s.at)}` : 'Lecture…'}</span>{/if}
        </li>
      {/each}
    </ul>
    <p class="quiet mode">{board.dryRun ? 'Simulation : tes applications ne sont pas modifiées.' : 'Mode réel : tes actions sont transmises aux applications, sauf les suppressions.'}</p>
    <a class="btn" href="#reglages">Réglages</a>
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
  </section>

  <section>
    <h2>Prochain résumé Discord</h2>
    <p class="quiet">{moment(board.nextDigest)}{board.weekly ? ', avec le point de la semaine' : ''}.
      {#if !board.discord}<a href="#reglages">Ajoute un webhook</a> pour le recevoir.{/if}</p>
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
    <h2>Journal</h2>
    {#if board.journal.length}
      <ol class="journal">
        {#each board.journal.slice(0, 12) as j}
          <li class={{ bad: j.failed }}><time datetime={j.at}>{moment(j.at)}</time><span>{j.text}{#if j.simulated}<em>{' (simulé)'}</em>{/if}</span></li>
        {/each}
      </ol>
    {:else}<p class="quiet">Tes actions et les résumés envoyés s'afficheront ici.</p>{/if}
  </section>
</div>

<style>
  .split { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 440px), 1fr)); gap: 0 clamp(28px, 5vw, 80px); }
  .bad { color: var(--orange) !important; font-weight: 700; }
  .app { display: flex; justify-content: space-between; gap: 16px; }
  .app a { color: var(--text); text-underline-offset: 3px; } .app span:last-child { color: var(--text-2); }
  .mode { margin: 14px 0 18px; }
  .discord { background: var(--ink-2); border-radius: 8px; padding: 18px 20px; font-size: .92rem; overflow-wrap: anywhere; }
  .discord h3 { margin: 0 0 4px; font-size: .95rem; } .discord p { margin: 0; color: var(--text-2); } .discord b { color: var(--text); }
  .discord > div + div { margin-top: 16px; }
  .room b { font: 900 2.6rem/1 var(--display); } .room { margin: 0 0 14px; }
  .bar { display: flex; gap: 2px; height: 22px; border-radius: 4px; overflow: hidden; }
  .bar i { flex: 0 1 0; }
  .films { background: var(--films); } .series { background: var(--series); } .other { background: var(--other); } .free { background: var(--ink-2); }
  dl { margin: 12px 0 0; font-size: .92rem; } dl div { display: flex; justify-content: space-between; padding: 3px 0; }
  dt i { display: inline-block; width: 11px; height: 11px; border-radius: 2px; margin-right: 9px; } dt i.free { outline: 1px solid var(--other); outline-offset: -1px; }
  dd { margin: 0; }
  .journal { list-style: none; margin: 0; padding: 0; font-size: .92rem; } .journal li { display: flex; gap: 14px; padding: 7px 0; }
  .journal span { min-width: 0; overflow-wrap: anywhere; }
  time { color: var(--text-2); white-space: nowrap; font-variant-numeric: tabular-nums; } em { font-style: normal; color: var(--mint); }
</style>
