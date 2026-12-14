<script lang="ts">
  import { telas, type Tela } from '../lib/telas'

  let { ativa, login, onabrir, onsair }: {
    ativa: Tela
    login: string
    onabrir: (t: Tela) => void
    onsair: () => void
  } = $props()
</script>

<nav aria-label="Menu principal">
  <div class="marca"><strong>piffer</strong><span>finanças</span></div>
  {#each telas as t (t.id)}
    <button class="item" class:ativo={t.id === ativa} aria-current={t.id === ativa ? 'page' : undefined} onclick={() => onabrir(t.id)}>
      <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={t.icone}></path></svg>
      {t.nome}
    </button>
  {/each}
  <div class="espaco"></div>
  <div class="rodape">
    <div>Conectado como <strong>{login}</strong></div>
    <button class="sair" onclick={onsair}>Sair</button>
  </div>
</nav>

<style>
  nav { width: 232px; flex: 0 0 232px; height: 100%; overflow-y: auto; padding: 24px 14px; display: flex; flex-direction: column; gap: 2px; color: #fff; background: var(--marinho); }
  .marca { display: flex; align-items: baseline; gap: 6px; padding: 0 10px 28px; }
  .marca strong { font-size: 22px; font-weight: 600; letter-spacing: -.02em; }
  .marca span { font-size: 15px; font-weight: 300; color: var(--menu-texto-2); }
  .item { display: flex; align-items: center; gap: 12px; min-height: 44px; padding: 0 12px; border-radius: 2px; border: 0; background: none; color: var(--menu-texto); font: inherit; font-size: 14px; text-align: left; cursor: pointer; }
  .item:hover { background: var(--menu-hover); }
  .item.ativo { background: var(--azul); color: #fff; font-weight: 500; }
  .espaco { flex: 1; }
  .rodape { border-top: 1px solid var(--marinho-linha); padding: 16px 10px 0; font-size: 12px; color: var(--menu-texto-2); display: flex; flex-direction: column; gap: 8px; }
  .rodape strong { color: #fff; font-weight: 500; }
  .sair { align-self: flex-start; border: 0; background: none; padding: 0; color: #fff; text-decoration: underline; font: inherit; cursor: pointer; }
</style>
