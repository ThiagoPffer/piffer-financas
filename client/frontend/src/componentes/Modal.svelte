<script lang="ts">
  import { onMount, type Snippet } from 'svelte'

  let { titulo, onfechar, largura = 760, cabecalho, children, rodape }: {
    titulo: string
    onfechar: () => void
    largura?: number
    cabecalho?: Snippet
    children: Snippet
    rodape?: Snippet
  } = $props()

  let caixa: HTMLDivElement
  const id = 'modal-' + Math.random().toString(36).slice(2)

  onMount(() => {
    const anterior = document.activeElement as HTMLElement | null
    caixa.querySelector<HTMLElement>('input, select, button')?.focus()
    return () => anterior?.focus()
  })

  function tecla(e: KeyboardEvent) {
    if (e.key === 'Escape') onfechar()
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="fundo" onkeydown={tecla}>
  <div class="caixa" role="dialog" aria-modal="true" aria-labelledby={id} style:max-width="{largura}px" bind:this={caixa}>
    <div class="topo">
      <h2 {id}>{titulo}</h2>
      {#if cabecalho}{@render cabecalho()}{/if}
    </div>
    <div class="corpo">{@render children()}</div>
    {#if rodape}<div class="rodape">{@render rodape()}</div>{/if}
  </div>
</div>

<style>
  .fundo { position: fixed; inset: 0; background: rgba(10, 31, 68, .45); display: flex; align-items: center; justify-content: center; padding: 24px; z-index: 10; }
  .caixa { width: 100%; max-height: 100%; background: var(--superficie); border-radius: 4px; box-shadow: 0 10px 40px rgba(0,0,0,.25); display: flex; flex-direction: column; }
  .topo { display: flex; justify-content: space-between; align-items: center; gap: 12px; flex-wrap: wrap; padding: 22px 28px 16px; border-bottom: 1px solid var(--linha); }
  h2 { margin: 0; font-size: 24px; font-weight: 400; color: var(--titulo); }
  .corpo { padding: 8px 28px; overflow: auto; }
  .rodape { padding: 16px 28px 22px; border-top: 1px solid var(--linha); display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
</style>
