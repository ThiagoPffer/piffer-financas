<script lang="ts">
  import { untrack } from 'svelte'
  import Grafico from '../componentes/Grafico.svelte'
  import { api, erroApi } from '../lib/api'
  import { nomeTipo, type Conta, type Registro, type TipoConta } from '../lib/contas'
  import { fmtMoeda, fmtNum, fmtVar, parseDinheiro } from '../lib/dinheiro'
  import { fmtData, fmtMesCurto } from '../lib/formato'

  let { contaId, onvoltar, onregistrar, recarregar = 0 }: {
    contaId: number
    onvoltar: () => void
    onregistrar: () => void
    recarregar?: number
  } = $props()

  const PAGINA = 20
  type Periodo = '3m' | '12m' | 'ano' | 'tudo'

  let conta = $state<(Conta & { saldo_brl?: number }) | null>(null)
  let registros = $state<Registro[]>([])
  let total = $state(0)
  let serie = $state<{ mes: string; valor: number | null }[]>([])
  let periodo = $state<Periodo>('12m')
  let erro = $state('')

  // edição da conta
  let editando = $state(false)
  let eNome = $state('')
  let eTipo = $state<TipoConta>('corrente')
  let eSoma = $state(true)

  // edição de registro
  let regEdit = $state<number | null>(null)
  let rData = $state('')
  let rValor = $state('')
  let confirmarExcluir = $state<number | null>(null)

  async function carregar() {
    try {
      const [c, s, sr] = await Promise.all([
        api.req<Conta>('GET', `/api/contas/${contaId}`),
        api.req<{ registros: Registro[]; total: number }>('GET', `/api/contas/${contaId}/saldos?limit=${Math.max(PAGINA, registros.length)}`),
        api.req<{ serie: { mes: string; valor: number | null }[] }>('GET', `/api/contas/${contaId}/serie?meses=0`),
      ])
      conta = c
      registros = s.registros
      total = s.total
      serie = sr.serie
      erro = ''
    } catch (e) {
      erro = erroApi(e).message
    }
  }

  async function carregarMais() {
    const s = await api.req<{ registros: Registro[]; total: number }>('GET', `/api/contas/${contaId}/saldos?limit=${PAGINA}&offset=${registros.length}`)
    registros = [...registros, ...s.registros]
    total = s.total
  }

  // Recarrega só quando a conta ou o sinal de recarga mudam. carregar() lê
  // `registros.length` antes do primeiro await; sem untrack o efeito passava a
  // depender de `registros`, que ele mesmo reatribui, e entrava em loop de
  // requisições.
  $effect(() => {
    contaId
    recarregar
    untrack(carregar)
  })

  const moeda = $derived(conta?.moeda ?? 'BRL')
  const valores = $derived(serie.map((p) => p.valor))
  const ultimo = (k: number) => (valores.length > k ? valores[valores.length - 1 - k] : null)
  const atual = $derived(conta?.saldo ?? null)
  const varMes = $derived(atual !== null && ultimo(1) !== null ? atual - ultimo(1)! : null)
  const var12 = $derived(atual !== null && ultimo(12) !== null ? atual - ultimo(12)! : null)

  const recorte = $derived.by(() => {
    const ano = String(new Date().getFullYear())
    let s = serie
    if (periodo === '3m') s = serie.slice(-3)
    else if (periodo === '12m') s = serie.slice(-12)
    else if (periodo === 'ano') s = serie.filter((p) => p.mes.startsWith(ano))
    return s
  })

  function abrirEdicao() {
    if (!conta) return
    eNome = conta.nome
    eTipo = conta.tipo
    eSoma = conta.soma_total
    editando = true
  }

  async function salvarConta(e: SubmitEvent) {
    e.preventDefault()
    try {
      await api.req('PATCH', `/api/contas/${contaId}`, { nome: eNome, tipo: eTipo, soma_total: eSoma })
      editando = false
      await carregar()
    } catch (ex) {
      erro = erroApi(ex).message
    }
  }

  async function arquivar(v: boolean) {
    try {
      await api.req('PATCH', `/api/contas/${contaId}`, { arquivada: v })
      await carregar()
    } catch (ex) {
      erro = erroApi(ex).message
    }
  }

  async function excluirConta() {
    try {
      await api.req('DELETE', `/api/contas/${contaId}`)
      onvoltar()
    } catch (ex) {
      erro = erroApi(ex).message
    }
  }

  function editarRegistro(r: Registro) {
    regEdit = r.id
    rData = r.data
    rValor = fmtNum(r.valor)
    confirmarExcluir = null
  }

  async function salvarRegistro(id: number) {
    const v = parseDinheiro(rValor)
    if (v === null) {
      erro = 'Valor inválido.'
      return
    }
    try {
      await api.req('PATCH', `/api/saldos/${id}`, { data: rData, valor: v })
      regEdit = null
      await carregar()
    } catch (ex) {
      erro = erroApi(ex).message
    }
  }

  async function excluirRegistro(id: number) {
    try {
      await api.req('DELETE', `/api/saldos/${id}`)
      confirmarExcluir = null
      registros = registros.filter((r) => r.id !== id)
      await carregar()
    } catch (ex) {
      erro = erroApi(ex).message
    }
  }

  const descricao = $derived(conta ? `${nomeTipo[conta.tipo]} · ${conta.moeda} · ${conta.soma_total ? (conta.moeda === 'USD' ? 'convertida pela PTAX' : conta.tipo === 'nao_liquido' ? 'entra no total não-líquido' : 'entra no total líquido') : 'fora dos totais'}${conta.arquivada_em ? ` · arquivada em ${fmtData(conta.arquivada_em)}` : ''}` : '')
</script>

<nav class="trilha" aria-label="Trilha"><button class="btn link" onclick={onvoltar}>Contas e saldos</button> <span>/ {conta?.nome ?? ''}</span></nav>

{#if conta}
  <div class="cabecalho">
    <div>
      <h1>{conta.nome}</h1>
      <div class="sub">{descricao}</div>
    </div>
    <div class="acoes">
      <button class="btn" onclick={abrirEdicao}>Editar conta</button>
      {#if total === 0}
        <button class="btn" onclick={excluirConta}>Excluir</button>
      {:else if conta.arquivada_em}
        <button class="btn" onclick={() => arquivar(false)}>Reativar</button>
      {:else}
        <button class="btn" onclick={() => arquivar(true)}>Arquivar</button>
      {/if}
      <button class="btn primario" onclick={onregistrar} disabled={!!conta.arquivada_em}>Registrar saldo</button>
    </div>
  </div>
  {#if erro}<div class="erro" role="alert">{erro}</div>{/if}

  {#if editando}
    <form class="card edicao" onsubmit={salvarConta}>
      <div class="k">Editar conta</div>
      <div class="linha">
        <div><label class="lbl" for="en">Nome</label><input class="inp caixa" id="en" bind:value={eNome} required /></div>
        <div>
          <label class="lbl" for="et">Tipo</label>
          <select class="inp caixa" id="et" bind:value={eTipo}>
            <option value="corrente">Corrente</option><option value="investimento">Investimento</option><option value="nao_liquido">Não-líquido</option>
            {#if conta.moeda === 'BRL'}<option value="beneficio">Benefício (VA/VR)</option>{/if}
          </select>
        </div>
        <label class="check"><input type="checkbox" bind:checked={eSoma} /> Somar no total do grupo</label>
      </div>
      <div class="acoes"><button class="btn primario" type="submit">Salvar</button><button class="btn" type="button" onclick={() => (editando = false)}>Cancelar</button></div>
      <div class="nota">A moeda não muda depois de criada a conta.</div>
    </form>
  {/if}

  <div class="indicadores">
    <div class="card"><div class="k">Saldo atual</div><div class="grande">{fmtMoeda(atual, moeda)}</div>{#if conta.saldo_brl !== undefined}<div class="nota">≈ {fmtMoeda(conta.saldo_brl)}</div>{/if}</div>
    <div class="card"><div class="k">Variação no mês</div><div class="grande" class:pos={varMes !== null && varMes > 0} class:neg={varMes !== null && varMes < 0}>{varMes === null ? '—' : (varMes >= 0 ? '+ ' : '') + fmtMoeda(varMes, moeda)}</div></div>
    <div class="card"><div class="k">Variação em 12 meses</div><div class="grande" class:pos={var12 !== null && var12 > 0} class:neg={var12 !== null && var12 < 0}>{var12 === null ? '—' : (var12 >= 0 ? '+ ' : '') + fmtMoeda(var12, moeda)}</div></div>
  </div>

  <div class="card">
    <div class="topo-grafico">
      <div class="k">Evolução do saldo</div>
      <div class="seg" role="group" aria-label="Período">
        {#each [['3m', '3m'], ['12m', '12m'], ['ano', String(new Date().getFullYear())], ['tudo', 'Tudo']] as [id, rot]}
          <button aria-pressed={periodo === id} onclick={() => (periodo = id as Periodo)}>{rot}</button>
        {/each}
      </div>
    </div>
    <Grafico rotulo="Saldo de {conta.nome} no fim de cada mês" rotulos={recorte.map((p) => fmtMesCurto(p.mes))} series={[{ nome: conta.nome, cor: '#1a56b8', valores: recorte.map((p) => p.valor) }]} />
  </div>

  <div class="card sem-pad">
    <div class="k titulo">Registros de saldo</div>
    <table class="t">
      <thead><tr><th scope="col">Data</th><th scope="col" class="num">Saldo</th><th scope="col" class="num">Variação</th><th scope="col">Origem</th><th scope="col">Ações</th></tr></thead>
      <tbody>
        {#each registros as r (r.id)}
          {#if regEdit === r.id}
            <tr>
              <th scope="row"><input class="inp caixa" type="date" aria-label="Data" bind:value={rData} /></th>
              <td class="num"><input class="inp caixa valor" aria-label="Saldo" inputmode="decimal" bind:value={rValor} /></td>
              <td></td><td></td>
              <td><button class="btn link" onclick={() => salvarRegistro(r.id)}>Salvar</button> · <button class="btn link" onclick={() => (regEdit = null)}>Cancelar</button></td>
            </tr>
          {:else}
            <tr>
              <th scope="row">{fmtData(r.data)}</th>
              <td class="num">{fmtNum(r.valor)}</td>
              <td class="num" class:pos={(r.variacao ?? 0) > 0} class:neg={(r.variacao ?? 0) < 0}>{fmtVar(r.variacao)}</td>
              <td>{r.origem === 'manual' ? 'Manual' : 'Importado'}</td>
              <td>
                {#if confirmarExcluir === r.id}
                  <button class="btn link perigo" onclick={() => excluirRegistro(r.id)}>Confirmar exclusão</button> · <button class="btn link" onclick={() => (confirmarExcluir = null)}>Cancelar</button>
                {:else}
                  <button class="btn link" onclick={() => editarRegistro(r)}>Editar</button> · <button class="btn link" onclick={() => (confirmarExcluir = r.id)}>Excluir</button>
                {/if}
              </td>
            </tr>
          {/if}
        {:else}
          <tr><td colspan="5" class="vazio">Nenhum saldo registrado.</td></tr>
        {/each}
      </tbody>
    </table>
    {#if total > 0}
      <div class="mais">Mostrando {registros.length} de {total}{#if registros.length < total} · <button class="btn link" onclick={carregarMais}>Carregar mais</button>{/if}</div>
    {/if}
  </div>
{:else if erro}
  <div class="erro" role="alert">{erro}</div>
{/if}

<style>
  .trilha { font-size: 14px; color: var(--texto-3); display: flex; gap: 6px; align-items: center; }
  .indicadores { display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 16px; }
  .grande { font-size: 24px; font-weight: 400; }
  .topo-grafico { display: flex; justify-content: space-between; align-items: center; gap: 12px; flex-wrap: wrap; }
  .sem-pad { padding: 0; overflow: hidden; gap: 0; }
  .titulo { padding: 14px 16px 10px; }
  .mais { padding: 12px 16px; font-size: 13px; color: var(--texto-3); }
  .vazio { color: var(--texto-3); font-size: 13px; }
  .caixa { height: 36px; border: 1px solid var(--borda-campo); border-radius: 2px; padding: 0 8px; font-size: 14px; background: var(--superficie); }
  .valor { text-align: right; width: 140px; }
  .edicao .linha { display: flex; gap: 16px; flex-wrap: wrap; align-items: flex-end; }
  .edicao .linha > div { flex: 1 1 200px; }
  .check { display: flex; gap: 8px; align-items: center; font-size: 13px; color: var(--texto-2); }
  .acoes { display: flex; gap: 8px; flex-wrap: wrap; }
  .perigo { color: var(--erro); }
</style>
