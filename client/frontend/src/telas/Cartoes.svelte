<script lang="ts">
  import { untrack } from 'svelte'
  import { api, erroApi } from '../lib/api'
  import { dataISO, dd, diaMesISO, type Cartao, type DetalheFatura, type ResumoFatura } from '../lib/cartoes'
  import type { Conta } from '../lib/contas'
  import { fmtMoeda, fmtNum } from '../lib/dinheiro'
  import { competencia, fmtCompetencia, mesesAbrev } from '../lib/fluxo'
  import { fmtDiaMes } from '../lib/formato'

  let { alvo = null, oncompra, onfluxo, recarregar = 0 }: {
    alvo?: { cartao: number; competencia: string } | null
    oncompra: (cartaoId?: number, compraId?: number) => void
    onfluxo: (competencia: string) => void
    recarregar?: number
  } = $props()

  const hoje = new Date()
  const inicial = untrack(() => alvo)
  let comp = $state(inicial?.competencia ?? competencia(hoje.getFullYear(), hoje.getMonth() + 1))
  let selecionado = $state<number | null>(inicial?.cartao ?? null)
  let resumo = $state<ResumoFatura[]>([])
  let detalhe = $state<DetalheFatura | null>(null)
  let erro = $state('')

  // formulário de cartão
  let formAberto = $state(false)
  let editId = $state<number | null>(null)
  let fNome = $state('')
  let fFech = $state(1)
  let fVenc = $state(10)
  let fConta = $state<number | null>(null)
  let contas = $state<Conta[]>([])
  let msgForm = $state('')

  async function carregarResumo() {
    try {
      resumo = (await api.req<{ faturas: ResumoFatura[] }>('GET', `/api/faturas/${comp}`)).faturas
      if (selecionado === null && resumo.length) selecionado = resumo[0].cartao.id
      erro = ''
    } catch (e) {
      erro = erroApi(e).message
    }
  }

  $effect(() => {
    recarregar
    comp
    carregarResumo()
  })

  $effect(() => {
    recarregar
    const id = selecionado
    const c = comp
    if (id === null) return
    api.req<DetalheFatura>('GET', `/api/cartoes/${id}/faturas/${c}`).then((d) => (detalhe = d)).catch((e) => (erro = erroApi(e).message))
  })

  function mover(delta: number) {
    const [a, m] = comp.split('-').map(Number)
    const d = new Date(a, m - 1 + delta, 1)
    comp = competencia(d.getFullYear(), d.getMonth() + 1)
  }

  async function abrirForm(k?: Cartao) {
    formAberto = true
    msgForm = ''
    editId = k?.id ?? null
    fNome = k?.nome ?? ''
    fFech = k?.dia_fechamento ?? 1
    fVenc = k?.dia_vencimento ?? 10
    fConta = k?.conta_id ?? null
    if (!contas.length) contas = (await api.req<{ contas: Conta[] }>('GET', '/api/contas')).contas.filter((c) => c.tipo !== 'beneficio' && c.moeda === 'BRL')
  }

  async function salvarCartao(e: SubmitEvent) {
    e.preventDefault()
    const corpo = { nome: fNome, dia_fechamento: Number(fFech), dia_vencimento: Number(fVenc), conta_id: fConta }
    try {
      if (editId) await api.req('PUT', `/api/cartoes/${editId}`, corpo)
      else selecionado = (await api.req<Cartao>('POST', '/api/cartoes', corpo)).id
      formAberto = false
      await carregarResumo()
    } catch (ex) {
      msgForm = erroApi(ex).message
    }
  }

  async function arquivar() {
    if (!editId) return
    try {
      await api.req('PUT', `/api/cartoes/${editId}`, { nome: fNome, dia_fechamento: Number(fFech), dia_vencimento: Number(fVenc), conta_id: fConta, arquivado: true })
      formAberto = false
      if (selecionado === editId) selecionado = null
      detalhe = null
      await carregarResumo()
    } catch (ex) {
      msgForm = erroApi(ex).message
    }
  }

  const mesCurto = (c: string) => mesesAbrev[Number(c.slice(5)) - 1]
</script>

<div class="cabecalho">
  <h1>Cartões e faturas</h1>
  <div class="acoes">
    <button class="btn" onclick={() => abrirForm()}>+ Novo cartão</button>
    <button class="btn primario" onclick={() => oncompra(selecionado ?? undefined)} disabled={!resumo.length}>+ Compra no cartão</button>
  </div>
</div>
{#if erro}<div class="erro" role="alert">{erro}</div>{/if}

<div class="layout">
  <div class="coluna">
    {#each resumo as r (r.cartao.id)}
      <button class="card cartao" class:ativo={selecionado === r.cartao.id} aria-pressed={selecionado === r.cartao.id} onclick={() => (selecionado = r.cartao.id)}>
        <strong>{r.cartao.nome}</strong>
        <span class="nota">Fecha dia {dd(r.cartao.dia_fechamento)} · vence dia {dd(r.cartao.dia_vencimento)}<br />{r.cartao.conta_nome ? `Paga pela conta ${r.cartao.conta_nome}` : 'Sem conta pagadora'}</span>
        <span class="valor">{fmtMoeda(r.total)}</span>
        <span class="nota">Fatura de {fmtCompetencia(comp).split('/')[0]} · {r.situacao}</span>
      </button>
    {:else}
      <div class="card nota">Nenhum cartão. Cadastre com nome, dia de fechamento, dia de vencimento e conta pagadora.</div>
    {/each}

    {#if formAberto}
      <form class="card form" onsubmit={salvarCartao}>
        <div class="k">{editId ? 'Editar cartão' : 'Novo cartão'}</div>
        <div><label class="lbl" for="kn">Nome</label><input class="inp" id="kn" bind:value={fNome} required /></div>
        <div class="par">
          <div><label class="lbl" for="kf">Dia de fechamento</label><input class="inp" id="kf" type="number" min="1" max="31" bind:value={fFech} required /></div>
          <div><label class="lbl" for="kv">Dia de vencimento</label><input class="inp" id="kv" type="number" min="1" max="31" bind:value={fVenc} required /></div>
        </div>
        <div>
          <label class="lbl" for="kc">Conta pagadora</label>
          <select class="inp" id="kc" bind:value={fConta}>
            <option value={null}>Nenhuma</option>
            {#each contas as c (c.id)}<option value={c.id}>{c.nome}</option>{/each}
          </select>
        </div>
        <div class="acoes-form">
          <button class="btn primario" type="submit">Salvar</button>
          <button class="btn" type="button" onclick={() => (formAberto = false)}>Cancelar</button>
          {#if editId}<button class="btn link" type="button" onclick={arquivar}>Arquivar</button>{/if}
        </div>
        {#if msgForm}<div class="erro">{msgForm}</div>{/if}
        <div class="nota">Mudar fechamento ou vencimento não move compras já lançadas.</div>
      </form>
    {/if}
  </div>

  {#if detalhe}
    {@const d = detalhe}
    <div class="detalhe">
      <div class="card">
        <div class="nav">
          <button class="btn" aria-label="Fatura anterior" onclick={() => mover(-1)}>‹</button>
          <div class="centro"><div class="k">Fatura {d.cartao.nome}</div><strong>{fmtCompetencia(d.fatura.competencia)}</strong></div>
          <button class="btn" aria-label="Próxima fatura" onclick={() => mover(1)}>›</button>
        </div>
        <div class="info">
          <div>Período<br /><strong>{diaMesISO(d.fatura.periodo_inicio)} a {diaMesISO(d.fatura.periodo_fim)}</strong></div>
          <div>Vencimento<br /><strong>{dataISO(d.fatura.vencimento)}</strong></div>
          <div>Situação<br /><span class="tag">{d.situacao === 'fechada' ? 'Fechada' : 'Aberta'}</span></div>
          <div class="dir"><button class="btn link" onclick={() => abrirForm(d.cartao)}>Editar cartão</button></div>
        </div>
      </div>

      <div class="card sem-pad">
        <table class="t fixa">
          <colgroup><col style="width: 80px" /><col /><col style="width: 90px" /><col style="width: 120px" /></colgroup>
          <thead><tr><th scope="col">Compra</th><th scope="col">Descrição</th><th scope="col">Parcela</th><th scope="col" class="num">Valor</th></tr></thead>
          <tbody>
            {#each d.itens as it (it.compra_id)}
              <tr class="clicavel" onclick={() => oncompra(d.cartao.id, it.compra_id)}>
                <td>{fmtDiaMes(it.data)}</td>
                <th scope="row"><button class="btn link texto" onclick={(e) => { e.stopPropagation(); oncompra(d.cartao.id, it.compra_id) }}>{it.descricao}</button></th>
                <td>{#if it.parcelas > 1}<span class="tag">{it.n}/{it.parcelas}</span>{:else}<span class="nota">à vista</span>{/if}</td>
                <td class="num" class:pos={it.valor > 0}>{fmtNum(it.valor)}</td>
              </tr>
            {:else}
              <tr><td colspan="4" class="nota">Nenhuma compra nesta fatura.</td></tr>
            {/each}
          </tbody>
          <tfoot><tr><th scope="row">TOTAL</th><td></td><td class="nota">{d.itens.length} {d.itens.length === 1 ? 'item' : 'itens'}</td><td class="num">{fmtNum(d.total)}</td></tr></tfoot>
        </table>
        <div class="rodape-fatura nota">O total entra no fluxo de {fmtCompetencia(d.fatura.competencia).split('/')[0]} como “Fatura {d.cartao.nome}”. <button class="btn link" onclick={() => onfluxo(d.fatura.competencia)}>Ver no fluxo</button></div>
      </div>

      <div class="card">
        <div class="k">Parcelas já comprometidas</div>
        <div class="comprometido">
          {#each d.comprometido as c}
            <div>{mesCurto(c.competencia)}<br /><strong>{fmtNum(c.total)}</strong></div>
          {/each}
        </div>
      </div>
    </div>
  {/if}
</div>

<style>
  .layout { display: flex; gap: 16px; flex-wrap: wrap; align-items: flex-start; }
  .coluna { flex: 1 1 260px; max-width: 340px; display: flex; flex-direction: column; gap: 12px; }
  .detalhe { flex: 3 1 520px; min-width: 0; display: flex; flex-direction: column; gap: 12px; }
  .cartao { text-align: left; font: inherit; color: inherit; cursor: pointer; gap: 6px; }
  .cartao strong { font-size: 16px; font-weight: 600; }
  .cartao.ativo { border-color: var(--azul); box-shadow: 0 0 0 1px var(--azul); }
  .cartao .valor { font-size: 22px; }
  .form { gap: 12px; }
  .inp { height: 40px; border: 1px solid var(--borda-campo); border-radius: 2px; padding: 0 10px; font-size: 14px; background: var(--superficie); }
  .par { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  .acoes-form { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
  .nav { display: flex; align-items: center; gap: 12px; }
  .nav .btn { min-width: 40px; padding: 0; font-size: 18px; }
  .centro { flex: 1; text-align: center; }
  .centro strong { font-size: 18px; font-weight: 500; }
  .info { display: flex; gap: 32px; flex-wrap: wrap; font-size: 13px; color: var(--texto-3); }
  .info strong { color: var(--texto); font-size: 14px; font-weight: 500; }
  .info .dir { margin-left: auto; align-self: flex-end; }
  .tag { font-size: 12px; color: var(--texto-2); background: var(--realce); padding: 3px 8px; border-radius: 2px; }
  .sem-pad { padding: 0; overflow: hidden; gap: 0; }
  .clicavel { cursor: pointer; }
  .clicavel:hover td, .clicavel:hover th { background: var(--superficie-2); }
  .btn.link.texto { color: inherit; font-weight: 500; text-align: left; }
  .rodape-fatura { padding: 12px 16px; }
  .comprometido { display: grid; grid-template-columns: repeat(6, 1fr); gap: 12px; font-size: 13px; color: var(--texto-3); }
  .comprometido strong { color: var(--texto); font-weight: 500; font-variant-numeric: tabular-nums; }
</style>
