<script>
  import Ticket from './Ticket.svelte'
  import Muted from './Muted.svelte'
  import { count } from './lib.js'
  let { board, act, reading } = $props()

  const group = (g) => board.cards.filter((c) => c.group === g && !c.muted)
  const pending = $derived(group('pending'))
  const overdue = $derived(group('overdue'))
  const unset = $derived(board.services.filter((s) => s.unset))
  const incomplete = $derived(unset.length || board.services.some((s) => s.error))
</script>

<h1 class="marquee">
  {#if unset.length === board.services.length}
    <a class="pink" href="#reglages">Branche tes applications</a>
  {:else if reading}
    Lecture de tes applications…
  {:else if pending.length + overdue.length === 0}
    {incomplete ? 'Il me manque des applications pour te répondre.' : "Rien ne t'attend. Bon film."}
  {:else}
    {#if pending.length}<a class="pink" href="#pending">{count(pending.length, 'demande', 'demandes')} à valider</a>{/if}
    {#if overdue.length}<a class="orange" href="#overdue">{overdue.length} en retard</a>{/if}
  {/if}
</h1>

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

<Muted cards={board.cards.filter((c) => c.muted && c.group !== 'sleeping')} {act} one="demande masquée" many="demandes masquées" />

<style>
  .tickets { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 370px), 1fr)); gap: 18px; }
</style>
