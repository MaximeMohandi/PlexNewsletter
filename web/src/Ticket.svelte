<script>
  import Poster from './Poster.svelte'
  import { since } from './lib.js'
  let { card, now, act } = $props()

  let busy = $state(false)
  let stamp = $state('')
  let refusing = $state(false)

  const pending = $derived(card.group === 'pending')
  const searchable = $derived(card.group === 'overdue' && card.mediaId)
  const main = $derived(pending ? 'approve' : searchable ? 'search' : null)
  const label = { approve: 'Approuver', search: 'Chercher' }

  async function run(action) {
    busy = true
    refusing = false
    const res = await act(action, card)
    busy = false
    if (!res) return
    stamp = res.simulated ? 'Simulé' : { approve: 'Approuvée', decline: 'Refusée', search: 'Recherche lancée' }[action]
    // Le board affiché n'est remplacé qu'une fois le talon tombé.
    setTimeout(() => {
      res.done()
      if (res.simulated || action === 'search') setTimeout(() => (stamp = ''), 2600)
    }, 900)
  }
</script>

<article class={["ticket", card.group, { torn: stamp }]}>
  <div class="body">
    <div class="poster"><Poster src={card.poster} title={card.title} /></div>
    <div class="text">
      <h3>{card.title}</h3>
      <p>{card.year ? `${card.year}, ` : ''}{card.kind === 'movie' ? 'film' : 'série'}</p>
      {#if card.reason}<p class="reason">{card.reason}</p>{/if}
      <p class="who">
        {card.by ? `${card.by}, ` : ''}{pending ? 'demandé il y a' : 'depuis'} {since(card.since, now)}
      </p>
      <div class="minor">
        {#if pending}
          {#if refusing}
            <button onclick={() => run('decline')} disabled={busy}>Confirmer le refus</button>
            <button onclick={() => (refusing = false)}>Garder</button>
          {:else}
            <button onclick={() => (refusing = true)} disabled={busy || !!stamp}>Refuser</button>
          {/if}
        {:else}
          <button onclick={() => act('mute', card)}>Masquer</button>
        {/if}
        {#if card.link && main}<a href={card.link} target="_blank" rel="noreferrer">Ouvrir</a>{/if}
      </div>
    </div>
    {#if stamp}<span class="stamp" role="status">{stamp}</span>{/if}
  </div>
  {#if main}
    <button class="stub" onclick={() => run(main)} disabled={busy || !!stamp} aria-label="{label[main]} : {card.title}">
      <span>{busy ? 'Envoi' : label[main]}</span>
    </button>
  {:else}
    <a class="stub" href={card.link} target="_blank" rel="noreferrer" aria-label="Voir {card.title}"><span>Voir</span></a>
  {/if}
</article>

<style>
  .ticket { --paper: var(--pink); --notch: 9px; display: flex; color: var(--ink); min-width: 0; }
  .overdue { --paper: var(--orange); }
  .body, .stub {
    background: var(--paper);
    transition: transform .25s;
  }
  .body {
    position: relative; flex: 1; min-width: 0; display: flex; gap: 16px; padding: 14px 18px 14px 14px;
    border-radius: 5px 0 0 5px;
    mask: radial-gradient(circle at 100% 0, #0000 var(--notch), #000 calc(var(--notch) + .5px)) top / 100% 51% no-repeat,
          radial-gradient(circle at 100% 100%, #0000 var(--notch), #000 calc(var(--notch) + .5px)) bottom / 100% 51% no-repeat;
  }
  .poster { flex: 0 0 92px; align-self: start; border-radius: 2px; overflow: hidden; }
  .text { min-width: 0; display: flex; flex-direction: column; flex: 1; }
  h3 { font: 800 1.75rem/.95 var(--display); margin: 0 0 5px; overflow-wrap: anywhere; text-wrap: balance; }
  p { margin: 0; font-size: .9rem; line-height: 1.35; }
  .reason { font-weight: 700; margin-top: 5px; }
  .who { margin-top: 5px; }
  .minor { margin-top: auto; padding-top: 8px; display: flex; flex-wrap: wrap; gap: 0 16px; }
  .minor button, .minor a {
    all: unset; cursor: pointer; font-size: .85rem; font-weight: 600; padding: 6px 0;
    text-decoration: underline; text-underline-offset: 3px; text-decoration-thickness: 1px;
  }
  .minor :is(button, a):hover { text-decoration-thickness: 2px; }
  .minor button:disabled { opacity: .5; cursor: default; }

  .stub {
    position: relative; flex: 0 0 65px; margin-left: -1px; border: 0; padding: 0; cursor: pointer; color: inherit; text-decoration: none;
    display: grid; place-items: center; border-radius: 0 5px 5px 0; transform-origin: 0 100%;
    mask: radial-gradient(circle at 0 0, #0000 var(--notch), #000 calc(var(--notch) + .5px)) top / 100% 51% no-repeat,
          radial-gradient(circle at 0 100%, #0000 var(--notch), #000 calc(var(--notch) + .5px)) bottom / 100% 51% no-repeat;
  }
  .stub::before { content: ''; position: absolute; left: 0; top: 14px; bottom: 14px; border-left: 2px dashed rgb(16 33 43 / .45); }
  .stub span { writing-mode: vertical-rl; rotate: 180deg; font: 800 1.5rem/1 var(--display); }
  .stub:hover:not(:disabled) { transform: rotate(3deg) translateX(2px); }
  .stub:active:not(:disabled) { transform: rotate(6deg) translateX(4px); }
  .torn .stub { animation: tear .85s cubic-bezier(.5, 0, .8, .5) forwards; }
  @keyframes tear {
    25% { transform: rotate(9deg) translate(8px, 0); opacity: 1; }
    100% { transform: rotate(38deg) translate(60px, 190px); opacity: 0; }
  }
  .stamp {
    position: absolute; right: 14px; bottom: 16px; rotate: -7deg; padding: 4px 10px; border: 3px solid var(--ink); border-radius: 4px;
    font: 900 1.4rem/1 var(--display); background: var(--paper); animation: stamp .22s ease-out;
  }
  @keyframes stamp { from { scale: 1.9; opacity: 0; } }
  @media (max-width: 480px) { .poster { flex-basis: 76px; } .body { gap: 12px; } h3 { font-size: 1.5rem; } .stub { flex-basis: 54px; } .minor :is(button, a) { padding: 10px 0; } }
</style>
