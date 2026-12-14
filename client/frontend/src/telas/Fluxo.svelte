<script lang="ts">
  import { untrack } from 'svelte'
  import { api, erroApi } from '../lib/api'
  import { fmtMoeda, fmtNum } from '../lib/dinheiro'
  import { mesesAbrev, nomeOrigem, competencia, type Ano, type BlocoAno, type Lancamento, type Mes } from '../lib/fluxo'

  let { onlancar, oncompra, onfatura, alvo = null, recarregar = 0 }: {
    onlancar: (competencia: string, l?: Lancamento) => void
    oncompra: () => void
    onfatura: (cartao: number, competencia: string) => void
    alvo?: string | null
    recarregar?: number
  } = $props()

  const hoje = new Date()
  const inicial = untrack(() => alvo)
  let modo = $state<'mes' | 'ano'>('mes')
  let ano = $state(inicial ? Number(inicial.slice(0, 4)) : hoje.getFullYear())
  let mes = $state(inicial ? Number(inicial.slice(5)) : hoje.getMonth() + 1)
  let dadosMes = $state<Mes | null>(null)
  let dadosAno = $state<Ano | null>(null)
  let erro = $state('')
  let busca = $state('')
  let origem = $state('')
  let mostrarVA = $state(false)
  let msgExport = $state('')

  const anos = $derived(Array.from({ length: Math.max(6, hoje.getFullYear() - 2023 + 2) }, (_, i) => hoje.getFullYear() + 1 - i))

  $effect(() => {
    recarregar
    local
    const a = ano
    const m = mes
    erro = ''
    if (modo === 'mes') {
      api.req<Mes>('GET', `/api/fluxo/${a}/${m}`).then((r) => (dadosMes = r)).catch((e) => (erro = erroApi(e).message))
    } else {
      api.req<Ano>('GET', `/api/fluxo/${a}`).then((r) => (dadosAno = r)).catch((e) => (erro = erroApi(e).message))
    }
  })

  const filtrados = $derived.by(() => {
    if (!dadosMes) return []
    const b = busca.trim().toLowerCase()
    return dadosMes.lancamentos.filter((l) => (!b || l.descricao.toLowerCase().includes(b)) && casaOrigem(l))
  })

  // "Recorrência" inclui os meses importados ligados a uma recorrência.
  function casaOrigem(l: Lancamento): boolean {
    if (!origem) return true
    if (origem === 'recorrencia') return l.origem === 'recorrencia' || l.recorrencia_id != null
    return l.origem === origem
  }

  // Exclusão direto na lista, com confirmação na própria linha.
  let excluindo = $state<number | null>(null)
  let local = $state(0)
  async function excluir(l: Lancamento) {
    erro = ''
    try {
      await api.req('DELETE', `/api/lancamentos/${l.id}`)
      excluindo = null
      local++
    } catch (e) {
      erro = erroApi(e).message
    }
  }

  function abrirMes(m: number) {
    mes = m
    modo = 'mes'
  }

  async function exportar() {
    msgExport = ''
    try {
      const p = await api.exportarFluxoAnual(ano)
      if (p) msgExport = `Exportado para ${p}`
    } catch (e) {
      msgExport = erroApi(e).message
    }
  }

  const val = (v: number | null) => (v === null ? '' : fmtNum(v))
</script>

{#snippet acoes(l: Lancamento)}
  <div class="acoes-linha">
    {#if excluindo === l.id}
      <button class="btn link perigo" onclick={() => excluir(l)}>Confirmar</button>
      <button class="btn link" onclick={() => (excluindo = null)}>Cancelar</button>
    {:else}
      <button class="btn link" onclick={() => onlancar(dadosMes!.competencia, l)}>Editar</button>
      <button class="btn link perigo" onclick={() => (excluindo = l.id)} title={l.recorrencia_id != null ? 'Exclui só este mês; a recorrência continua' : undefined}>Excluir</button>
    {/if}
  </div>
{/snippet}

<div class="cabecalho">
  <div class="titulo">
    <h1>{modo === 'mes' ? 'Fluxo mensal' : 'Fluxo anual'}</h1>
    <select class="ano" aria-label="Ano" bind:value={ano}>
      {#each anos as a}<option value={a}>{a}</option>{/each}
    </select>
    <div class="seg" role="group" aria-label="Visão">
      <button aria-pressed={modo === 'mes'} onclick={() => (modo = 'mes')}>Mês</button>
      <button aria-pressed={modo === 'ano'} onclick={() => (modo = 'ano')}>Ano (grade)</button>
    </div>
  </div>
  <div class="acoes">
    {#if modo === 'ano'}<button class="btn" onclick={exportar}>Exportar .xlsx</button>{/if}
    {#if modo === 'mes'}<button class="btn" onclick={oncompra}>+ Compra no cartão</button>{/if}
    <button class="btn primario" onclick={() => onlancar(competencia(ano, mes))}>+ Lançamento</button>
  </div>
</div>
{#if erro}<div class="erro" role="alert">{erro}</div>{/if}

{#if modo === 'mes'}
  <nav class="meses" aria-label="Meses">
    {#each mesesAbrev as m, i}
      <button class="m" aria-current={mes === i + 1 ? 'true' : undefined} onclick={() => (mes = i + 1)}>{m}</button>
    {/each}
  </nav>

  {#if dadosMes}
    {@const r = dadosMes.resumo}
    <div class="indicadores">
      <div class="card"><div class="k">Entradas</div><div class="grande">{fmtMoeda(r.entradas)}</div></div>
      <div class="card"><div class="k">Saídas</div><div class="grande">{fmtMoeda(r.saidas)}</div></div>
      <div class="card"><div class="k">TOTAL do mês</div><div class="grande" class:neg={r.total < 0}>{fmtMoeda(r.total)}</div></div>
      <div class="card"><div class="k">Acumulado no ano</div><div class="grande" class:neg={r.acumulado_ano < 0}>{fmtMoeda(r.acumulado_ano)}</div></div>
    </div>

    <div class="card sem-pad">
      <div class="topo">
        <div class="k">Movimentações financeiras</div>
        <div class="filtros">
          <input class="caixa" aria-label="Buscar" placeholder="Buscar descrição" bind:value={busca} />
          <select class="caixa" aria-label="Filtrar por origem" bind:value={origem}>
            <option value="">Todas as origens</option>
            <option value="manual">Manual</option>
            <option value="recorrencia">Recorrência</option>
            <option value="fatura">Fatura</option>
            <option value="importado">Importado</option>
          </select>
        </div>
      </div>
      <table class="t fixa">
        <colgroup><col style="width: 64px" /><col /><col style="width: 160px" /><col style="width: 140px" /><col style="width: 130px" /><col style="width: 150px" /></colgroup>
        <thead><tr><th scope="col">Dia</th><th scope="col">Descrição</th><th scope="col">Origem</th><th scope="col">Conta</th><th scope="col" class="num">Valor</th><th scope="col">Ações</th></tr></thead>
        <tbody>
          {#each filtrados as l (l.id || 'fatura-' + l.cartao_id)}
            <tr class:previsto={l.previsto} title={l.previsto ? 'Previsto' : undefined}>
              <td>{l.data.slice(8)}{#if l.data.slice(0, 7) !== l.competencia}<span class="outra" title="Data em outro mês: {l.data}">*</span>{/if}</td>
              <th scope="row">{l.descricao}</th>
              <td><span class="tag">{nomeOrigem[l.origem]}</span></td>
              <td>{l.conta_nome ?? '—'}</td>
              <td class="num" class:neg={l.valor < 0}>{fmtNum(l.valor)}</td>
              <td>
                {#if l.origem === 'fatura'}
                  <button class="btn link" onclick={() => onfatura(l.cartao_id!, l.competencia)}>Ver fatura</button>
                {:else}
                  {@render acoes(l)}
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="6" class="vazio">{dadosMes.lancamentos.length ? 'Nada encontrado com esse filtro.' : 'Nenhum lançamento neste mês.'}</td></tr>
          {/each}
        </tbody>
        <tfoot>
          <tr><th scope="row" colspan="4">TOTAL</th><td class="num">{fmtNum(r.total)}</td><td></td></tr>
          <tr><th scope="row" colspan="4">ACUMULADO NO ANO</th><td class="num">{fmtNum(r.acumulado_ano)}</td><td></td></tr>
        </tfoot>
      </table>
    </div>

    {@const va = dadosMes.beneficio}
    {#if va.lancamentos.length || va.saldo !== 0}
      <div class="card sem-pad">
        <div class="topo"><div class="k">VA/VR</div><span class="nota">Conta de benefício: fica fora do TOTAL do mês</span></div>
        <table class="t fixa">
          <colgroup><col /><col style="width: 160px" /><col style="width: 140px" /><col style="width: 130px" /><col style="width: 150px" /></colgroup>
          <thead><tr><th scope="col">Descrição</th><th scope="col">Origem</th><th scope="col">Conta</th><th scope="col" class="num">Valor</th><th scope="col">Ações</th></tr></thead>
          <tbody>
            {#each va.lancamentos as l (l.id || 'fatura-' + l.cartao_id)}
              <tr class:previsto={l.previsto} title={l.previsto ? 'Previsto' : undefined}>
                <th scope="row">{l.descricao}</th>
                <td><span class="tag">{nomeOrigem[l.origem]}</span></td>
                <td>{l.conta_nome}</td>
                <td class="num" class:neg={l.valor < 0}>{fmtNum(l.valor)}</td>
                <td>{@render acoes(l)}</td>
              </tr>
            {:else}
              <tr><td colspan="5" class="vazio">Nenhum lançamento de benefício neste mês.</td></tr>
            {/each}
          </tbody>
          <tfoot>
            <tr><th scope="row" colspan="3">GASTOS</th><td class="num">{fmtNum(va.gastos)}</td><td></td></tr>
            <tr><th scope="row" colspan="3">TOTAL do mês</th><td class="num">{fmtNum(va.total)}</td><td></td></tr>
            <tr><th scope="row" colspan="3">SALDO acumulado</th><td class="num">{fmtNum(va.saldo)}</td><td></td></tr>
          </tfoot>
        </table>
      </div>
    {/if}
  {/if}
{:else if dadosAno}
  <div class="legenda">
    <span>Visão no formato da planilha: uma linha por descrição, uma coluna por mês.</span>
    <span><em class="previsto">Itálico cinza</em> = previsto (recorrências e faturas futuras).</span>
    <span>Clique no mês para abrir o detalhe.</span>
    {#if msgExport}<span class="sucesso">{msgExport}</span>{/if}
  </div>
  {#snippet grade(b: BlocoAno, extras: [string, number[]][], antes: [string, number[]][] = [])}
    <div class="rolagem">
      <table class="t grade">
        <thead>
          <tr>
            <th scope="col" class="desc">Descrição</th>
            {#each mesesAbrev as m, i}<th scope="col" class="num"><button class="btn link" onclick={() => abrirMes(i + 1)}>{m}</button></th>{/each}
            <th scope="col" class="num">Ano</th>
          </tr>
        </thead>
        <tbody>
          {#each b.linhas as l}
            <tr>
              <th scope="row" class="desc">{l.descricao}</th>
              {#each l.valores as v, i}<td class="num" class:neg={v !== null && v < 0} class:previsto={l.previstos[i]}>{val(v)}</td>{/each}
              <td class="num forte">{fmtNum(l.total)}</td>
            </tr>
          {:else}
            <tr><td colspan="14" class="vazio">Nenhum lançamento em {ano}.</td></tr>
          {/each}
        </tbody>
        <tfoot>
          {#each antes as [rot, vs]}
            <tr><th scope="row" class="desc">{rot}</th>{#each vs as v}<td class="num">{fmtNum(v)}</td>{/each}<td></td></tr>
          {/each}
          <tr><th scope="row" class="desc">TOTAL</th>{#each b.totais as v}<td class="num">{fmtNum(v)}</td>{/each}<td class="num">{fmtNum(b.total)}</td></tr>
          {#each extras as [rot, vs]}
            <tr><th scope="row" class="desc">{rot}</th>{#each vs as v}<td class="num">{fmtNum(v)}</td>{/each}<td></td></tr>
          {/each}
        </tfoot>
      </table>
    </div>
  {/snippet}
  <div class="card sem-pad">
    {@render grade(dadosAno.movimentacao, [['ACUMULADO NO ANO', dadosAno.acumulado]])}
  </div>
  {#if dadosAno.beneficio.linhas.length}
    <div class="card sem-pad">
      <div class="topo">
        <div class="k">VA/VR (fora do TOTAL)</div>
        <button class="btn link" onclick={() => (mostrarVA = !mostrarVA)} aria-expanded={mostrarVA}>{mostrarVA ? 'Recolher' : 'Mostrar'}</button>
      </div>
      {#if mostrarVA}
        {@render grade(dadosAno.beneficio, [['SALDO', dadosAno.beneficio_saldo]], [['GASTOS', dadosAno.beneficio_gastos]])}
      {/if}
    </div>
  {/if}
{/if}

<style>
  .titulo { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; }
  .ano, .caixa { height: 36px; border: 1px solid var(--borda-campo); border-radius: 2px; padding: 0 8px; font: inherit; font-size: 14px; background: var(--superficie); }
  /* Meses ocupam a largura toda, em partes iguais; em telas estreitas, duas linhas de 6. */
  .meses { display: grid; grid-template-columns: repeat(12, minmax(0, 1fr)); gap: 4px; width: 100%; }
  @media (max-width: 640px) { .meses { grid-template-columns: repeat(6, minmax(0, 1fr)); } }
  .m { min-width: 0; min-height: 36px; border: 1px solid var(--borda); background: var(--superficie); border-radius: 2px; font: inherit; font-size: 14px; cursor: pointer; color: var(--texto); }
  .m[aria-current='true'] { background: var(--azul); border-color: var(--azul); color: #fff; font-weight: 500; }
  .indicadores { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 16px; }
  .grande { font-size: 24px; }
  .sem-pad { padding: 0; overflow: hidden; gap: 0; }
  .topo { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 8px; padding: 14px 16px 10px; }
  .filtros { display: flex; gap: 8px; flex-wrap: wrap; }
  .previsto, .previsto th, .previsto td, td.previsto { font-style: italic; color: var(--texto-3); }
  .tag { font-size: 12px; color: var(--texto-2); background: var(--realce); padding: 3px 8px; border-radius: 2px; white-space: nowrap; }
  .vazio { color: var(--texto-3); font-size: 13px; }
  .outra { color: var(--texto-3); margin-left: 2px; }
  .legenda { display: flex; gap: 16px; flex-wrap: wrap; font-size: 13px; color: var(--texto-3); }
  .rolagem { overflow-x: auto; }
  .grade { font-size: 13px; min-width: 1200px; }
  .grade th, .grade td { padding: 8px 8px; }
  .grade .desc { position: sticky; left: 0; background: var(--superficie); min-width: 200px; z-index: 1; }
  .grade thead .desc { background: var(--superficie-2); }
  .grade thead .btn.link { font-size: 12px; font-weight: 600; }
  .forte { font-weight: 600; }
  .acoes-linha { display: flex; gap: 12px; }
  .perigo { color: var(--erro) !important; }
</style>
