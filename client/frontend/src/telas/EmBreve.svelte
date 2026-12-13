<script lang="ts">
  import { telas, type Tela } from '../lib/telas'
  let { tela }: { tela: Tela } = $props()
  const info = $derived(telas.find((t) => t.id === tela)!)
</script>

<h1>{info.nome}</h1>
<section class="card">
  <div class="k">Em desenvolvimento</div>
  <p>Esta tela chega na {info.fin}. O login, a conexão segura e as configurações já funcionam.</p>
</section>

<style>
  p { margin: 0; font-size: 14px; color: var(--texto-2); }
  .card { max-width: 560px; }
</style>
