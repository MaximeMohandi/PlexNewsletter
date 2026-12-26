<script>
  import { count } from './lib.js'
  let { cards, act, one, many } = $props()
  let open = $state(false)
</script>

{#if cards.length}
  <section>
    <button class="btn" aria-expanded={open} onclick={() => (open = !open)}>{open ? 'Fermer' : `Voir ${count(cards.length, one, many)}`}</button>
    {#if open}
      <ul class="lines">{#each cards as c (c.key)}<li>{c.title} <button class="link" onclick={() => act('unmute', c)} aria-label="Réafficher {c.title}">Réafficher</button></li>{/each}</ul>
    {/if}
  </section>
{/if}

<style>
  ul { margin-top: 16px; max-width: 640px; }
  li { display: flex; justify-content: space-between; gap: 16px; }
</style>
