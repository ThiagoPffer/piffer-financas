<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import Modal from '../componentes/Modal.svelte'
  import { api, erroApi } from '../lib/api'
  import { dd, type Cartao, type Compra, type Parcela } from '../lib/cartoes'
  import { fmtNum, parseDinheiro } from '../lib/dinheiro'
  import { fmtCompetencia } from '../lib/fluxo'
  import { hojeISO } from '../lib/formato'

  let { compraId = null, cartaoPadrao = null, onfechar, onsalvo }: {
    compraId?: number | null
    cartaoPadrao?: number | null
    onfechar: () => void
    onsalvo: () => void
  } = $props()

  let cartoes = $state<Cartao[]>([])
  let cartaoId = $state<number | null>(untrack(() => cartaoPadrao))
  let descricao = $state('')
  let data = $state(hojeISO())
  let valorTxt = $state('')
  let n = $state(1)
  let credito = $state(false)
  let primeiraManual = $state('')
  let original = $state<Compra | null>(null)
  let previa = $state<Parcela[]>([])
  let erro = $state('')
  let erroPrevia = $state('')
  let salvando = $state(false)
  let confirmar = $state(false)

  onMount(async () => {
    try {
      cartoes = (await api.req<{ cartoes: Cartao[] }>('GET', '/api/cartoes')).cartoes
      if (cartaoId === null && cartoes.length) cartaoId = cartoes[0].id
      const id = untrack(() => compraId)
      if (id) {
        const c = await api.req<Compra>('GET', `/api/compras/${id}`)
        original = c
        cartaoId = c.cartao_id
        descricao = c.descricao
        data = c.data
        credito = c.valor_total > 0
        valorTxt = fmtNum(Math.abs(c.valor_total))
        n = c.parcelas
        // Compras importadas guardam a 1ª fatura explícita.
        if (c.origem === 'importado') primeiraManual = c.primeira_fatura
      }
    } catch (e) {
      erro = erroApi(e).message
    }
  })

  const valor = $derived.by(() => {
    const v = parseDinheiro(valorTxt)
    return v === null || v === 0 ? null : (credito ? 1 : -1) * Math.abs(v)
  })

  const corpo = $derived({ cartao_id: cartaoId, descricao: descricao.trim() || '—', data, valor_total: valor, parcelas: n, primeira_fatura: primeiraManual || undefined })

  // Prévia das parcelas calculada pela API (mesma regra de fechamento).
  $effect(() => {
    const b = corpo
    if (!b.cartao_id || b.valor_total === null || !/^\d{4}-\d{2}-\d{2}$/.test(b.data)) {
      previa = []
      return
    }
    const t = setTimeout(() => {
      api.req<{ parcelas: Parcela[] }>('POST', '/api/compras/simulacao', b)
        .then((r) => { previa = r.parcelas; erroPrevia = '' })
        .catch((e) => (erroPrevia = erroApi(e).message))
    }, 200)
    return () => clearTimeout(t)
  })

  async function salvar() {
    erro = ''
    if (valor === null) {
      erro = 'Informe um valor válido.'
      return
    }
    salvando = true
    try {
      const b = { ...corpo, descricao: descricao.trim() }
      if (compraId) await api.req('PUT', `/api/compras/${compraId}`, b)
      else await api.req('POST', '/api/compras', b)
      onsalvo()
    } catch (e) {
      erro = erroApi(e).message
    }
    salvando = false
  }

  async function excluir() {
    try {
      await api.req('DELETE', `/api/compras/${compraId}`)
      onsalvo()
    } catch (e) {
      erro = erroApi(e).message
    }
  }

  const valorParcela = $derived(previa.length > 1 ? previa[1].valor : previa[0]?.valor)
</script>

<Modal titulo={compraId ? 'Editar compra no cartão' : 'Compra no cartão'} {onfechar} largura={860}>
  <div class="duas">
    <form class="form" onsubmit={(e) => { e.preventDefault(); salvar() }}>
      <div>
        <label class="lbl" for="c">Cartão</label>
        <select class="inp" id="c" bind:value={cartaoId}>
          {#each cartoes as k (k.id)}<option value={k.id}>{k.nome} (fecha {dd(k.dia_fechamento)}, vence {dd(k.dia_vencimento)})</option>{/each}
        </select>
      </div>
      <div><label class="lbl" for="d">Descrição</label><input class="inp" id="d" bind:value={descricao} required /></div>
      <div class="par">
        <div><label class="lbl" for="dt">Data da compra</label><input class="inp" id="dt" type="date" bind:value={data} required /></div>
        <div><label class="lbl" for="v">Valor total</label><input class="inp" id="v" inputmode="decimal" placeholder="R$ 0,00" bind:value={valorTxt} required /></div>
      </div>
      <div>
        <span class="lbl">Parcelas</span>
        <div class="contador">
          <button type="button" class="btn" onclick={() => (n = Math.max(1, n - 1))} aria-label="Menos parcelas">−</button>
          <strong>{n}x</strong>
          <button type="button" class="btn" onclick={() => (n = Math.min(72, n + 1))} aria-label="Mais parcelas">+</button>
          {#if valorParcela !== undefined}<span class="nota">de R$ {fmtNum(Math.abs(valorParcela))}</span>{/if}
        </div>
      </div>
      <label class="check"><input type="checkbox" bind:checked={credito} /> Estorno ou crédito (valor positivo na fatura)</label>
      <div class="nota">Primeira fatura definida pela data de fechamento. Centavos de arredondamento vão para a 1ª parcela. Editar ou excluir a compra altera todas as parcelas.</div>
      {#if original?.origem === 'importado'}<div class="nota">Compra importada: 1ª fatura fixada em {fmtCompetencia(primeiraManual)}.</div>{/if}
      {#if erro}<div class="erro" role="alert">{erro}</div>{/if}
      <button type="submit" hidden aria-hidden="true"></button>
    </form>
    <div class="previa">
      <div class="k">Parcelas que serão geradas</div>
      {#if erroPrevia}<div class="erro">{erroPrevia}</div>{/if}
      <table class="t">
        <thead><tr><th scope="col">Parcela</th><th scope="col">Fatura</th><th scope="col" class="num">Valor</th></tr></thead>
        <tbody>
          {#each previa as p (p.n)}
            <tr><th scope="row">{p.n}/{previa.length}</th><td>{fmtCompetencia(p.fatura)}</td><td class="num">{fmtNum(p.valor)}</td></tr>
          {:else}
            <tr><td colspan="3" class="nota">Preencha cartão, data e valor.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>

  {#snippet rodape()}
    {#if compraId}
      {#if confirmar}
        <button class="btn link perigo" onclick={excluir}>Confirmar exclusão de todas as parcelas</button>
        <button class="btn link" onclick={() => (confirmar = false)}>Cancelar</button>
      {:else}
        <button class="btn link perigo" onclick={() => (confirmar = true)}>Excluir compra</button>
      {/if}
    {/if}
    <span class="espaco"></span>
    <button class="btn" onclick={onfechar}>Cancelar</button>
    <button class="btn primario" onclick={salvar} disabled={salvando || !cartoes.length}>Salvar compra</button>
  {/snippet}
</Modal>

<style>
  .duas { display: flex; gap: 24px; flex-wrap: wrap; padding: 12px 0; }
  .form { flex: 1 1 320px; display: flex; flex-direction: column; gap: 14px; }
  .previa { flex: 1 1 300px; display: flex; flex-direction: column; gap: 8px; max-height: 420px; overflow: auto; }
  .inp { height: 40px; border: 1px solid var(--borda-campo); border-radius: 2px; padding: 0 10px; font-size: 14px; background: var(--superficie); }
  .par { display: grid; grid-template-columns: 1fr 1fr; gap: 14px; }
  .contador { display: flex; align-items: center; gap: 10px; }
  .contador .btn { min-width: 40px; padding: 0; }
  .contador strong { min-width: 40px; text-align: center; font-size: 18px; font-weight: 500; }
  .check { display: flex; gap: 8px; align-items: center; font-size: 13px; color: var(--texto-2); }
  .espaco { flex: 1; }
  .perigo { color: var(--erro); }
</style>
