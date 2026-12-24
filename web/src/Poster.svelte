<script>
  let { src, title } = $props()
  let broken = $state(false)
</script>

{#if src && !broken}
  <img {src} alt="" loading="lazy" onerror={() => (broken = true)} />
{:else}
  <span class="blank" aria-hidden="true">{title}</span>
{/if}

<style>
  img, .blank { display: block; width: 100%; aspect-ratio: 2 / 3; object-fit: cover; }
  .blank {
    background: var(--ink-2); color: var(--text-2); padding: 8px; overflow: hidden;
    font: 700 1.05rem/1.05 var(--display); overflow-wrap: anywhere;
  }
</style>
