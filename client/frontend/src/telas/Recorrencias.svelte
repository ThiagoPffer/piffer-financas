<script lang="ts">
  import { onMount } from 'svelte'
  import Modal from '../componentes/Modal.svelte'
  import { api, erroApi } from '../lib/api'
  import type { Conta } from '../lib/contas'
  import { fmtNum, parseDinheiro } from '../lib/dinheiro'
  import { competencia, fmtCompetencia } from '../lib/fluxo'
  import { mesBarra, nomeSituacao, vigencia, type Recorrencia } from '../lib/recorrencias'

  let { onfluxo }: { onfluxo: (competencia: string) => void } = $props()

  const hoje = new Date()
  const mesAtual = competencia(hoje.getFullYear(), hoje.getMonth() + 1)
  /** Mês atual e os 12 seguintes, para "aplicar a partir de". */
  const mesesFuturos = Array.from({ length: 13 }, (_, i) => {
    const d = new Date(hoje.getFullYear(), hoje.getMonth() + i, 1)
    return competencia(d.getFullYear(), d.getMonth() + 1)
  })

  let lista = $state<Recorrencia[]>([])
  let contas = $state<Conta[]>([])
  let erro = $state('')

  // painel de edição (editando = null e aberto = true é criação)
  let aberto = $state(false)
  let editando = $state<Recorrencia | null>(null)
  let fDesc = $state('')
  let fEntrada = $state(false)
  let fValor = $state('')
  let fConta = $state<number | null>(null)
  let fDia = $state(5)
  let fVariavel = $state(false)
  let fInicio = $state(mesAtual)
  let fSemFim = $state(true)
  let fFim = $state('')
  let fAPartir = $state(mesesFuturos[1])
  let msg = $state('')
  let confirmarExcluir = $state(false)

  async function carregar() {
    try {
      lista = (await api.req<{ recorrencias: Recorrencia[] }>('GET', '/api/recorrencias')).recorrencias
      erro = ''
    } catch (e) {
      erro = erroApi(e).message
    }
  }

  onMount(async () => {
    await carregar()
    try {
      contas = (await api.req<{ contas: Conta[] }>('GET', '/api/contas')).contas.filter((c) => !c.arquivada_em)
    } catch (e) {
      erro = erroApi(e).message
    }
  })

  function abrir(r?: Recorrencia) {
    aberto = true
    editando = r ?? null
    msg = ''
    confirmarExcluir = false
    fDesc = r?.descricao ?? ''
    fEntrada = r ? r.valor > 0 : false
    fValor = r ? fmtNum(Math.abs(r.valor)) : ''
    fConta = r?.conta_id ?? null
    fDia = r?.dia ?? 5
    fVariavel = r?.variavel ?? false
    fInicio = r?.inicio ?? mesAtual
    fSemFim = !r?.fim
    fFim = r?.fim ?? ''
    // Mudança vale do próximo mês, como no wireframe; o mês atual continua disponível.
    fAPartir = mesesFuturos[1]
  }

  async function salvar() {
    msg = ''
    const v = parseDinheiro(fValor)
    if (v === null || v === 0) {
      msg = 'Informe um valor válido.'
      return
    }
    if (!fSemFim && !fFim) {
      msg = 'Escolha o mês final ou marque "Sem fim".'
      return
    }
    const corpo = {
      descricao: fDesc, valor: (fEntrada ? 1 : -1) * Math.abs(v), conta_id: fConta, dia: Number(fDia), variavel: fVariavel,
      fim: fSemFim ? null : fFim,
    }
    try {
      if (editando) await api.req('PUT', `/api/recorrencias/${editando.id}`, { ...corpo, a_partir_de: fAPartir })
      else await api.req('POST', '/api/recorrencias', { ...corpo, inicio: fInicio })
      aberto = false
      await carregar()
    } catch (ex) {
      msg = erroApi(ex).message
    }
  }

  async function acao(nome: 'pausar' | 'reativar' | 'encerrar') {
    if (!editando) return
    try {
      editando = await api.req<Recorrencia>('POST', `/api/recorrencias/${editando.id}/${nome}`)
      if (nome === 'encerrar') {
        fSemFim = false
        fFim = editando.fim ?? ''
      }
      await carregar()
    } catch (ex) {
      msg = erroApi(ex).message
    }
  }

  async function excluir() {
    if (!editando) return
    try {
      await api.req('DELETE', `/api/recorrencias/${editando.id}`)
      aberto = false
      await carregar()
    } catch (ex) {
      msg = erroApi(ex).message
    }
  }
</script>

<div class="cabecalho">
  <div>
    <h1>Recorrências</h1>
    <div class="nota">Lançamentos fixos gerados todo mês como previstos.</div>
  </div>
  <div class="acoes"><button class="btn primario" onclick={() => abrir()}>+ Nova recorrência</button></div>
</div>

{#if erro}<div class="erro" role="alert">{erro}</div>{/if}

<div class="layout">
  <div class="card sem-pad tabela">
    <table class="t fixa">
      <colgroup><col /><col style="width: 130px" /><col style="width: 56px" /><col style="width: 120px" /><col style="width: 170px" /><col style="width: 110px" /><col style="width: 70px" /></colgroup>
      <thead><tr><th scope="col">Descrição</th><th scope="col">Conta</th><th scope="col">Dia</th><th scope="col" class="num">Valor</th><th scope="col">Vigência</th><th scope="col">Situação</th><th scope="col">Ações</th></tr></thead>
      <tbody>
        {#each lista as r (r.id)}
          <tr class:inativa={r.situacao !== 'ativa'} class:sel={aberto && editando?.id === r.id}>
            <th scope="row">{r.descricao}{#if r.variavel}<span class="sub">valor variável</span>{/if}{#if r.proxima_mudanca}<span class="sub">{`muda em ${mesBarra(r.proxima_mudanca.a_partir_de)}: ${fmtNum(r.proxima_mudanca.valor)}`}</span>{/if}</th>
            <td>{r.conta_nome ?? '—'}</td>
            <td>{String(r.dia).padStart(2, '0')}</td>
            <td class="num" class:neg={r.valor < 0}>{r.variavel ? '≈ ' : ''}{fmtNum(r.valor)}</td>
            <td>{vigencia(r, mesAtual)}</td>
            <td><span class="tag" class:ok={r.situacao === 'ativa'}>{nomeSituacao[r.situacao]}</span></td>
            <td><button class="btn link" onclick={() => abrir(r)}>Editar</button></td>
          </tr>
        {:else}
          <tr><td colspan="7" class="vazio">Nenhuma recorrência. Use “+ Nova recorrência” ou marque “Repetir todo mês” num lançamento.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>

</div>

{#if aberto}
  <Modal titulo={editando ? `Editar: ${editando.descricao}` : 'Nova recorrência'} onfechar={() => (aberto = false)} largura={560}>
    <form class="form" onsubmit={(e) => { e.preventDefault(); salvar() }}>
      <div class="seg tipo" role="group" aria-label="Tipo">
        <button type="button" aria-pressed={!fEntrada} onclick={() => (fEntrada = false)}>Saída</button>
        <button type="button" aria-pressed={fEntrada} onclick={() => (fEntrada = true)}>Entrada</button>
      </div>
      <div><label class="lbl" for="rd">Descrição</label><input class="inp" id="rd" bind:value={fDesc} required /></div>
      <div class="par">
        <div><label class="lbl" for="rv">Valor</label><input class="inp" id="rv" inputmode="decimal" placeholder="R$ 0,00" bind:value={fValor} required /></div>
        <div><label class="lbl" for="rdia">Dia do mês</label><input class="inp" id="rdia" type="number" min="1" max="31" bind:value={fDia} required /></div>
      </div>
      <label class="check"><input type="checkbox" bind:checked={fVariavel} /> Valor variável (ajusto o valor real no mês)</label>
      <div>
        <label class="lbl" for="rc">Conta</label>
        <select class="inp" id="rc" bind:value={fConta}>
          <option value={null}>Sem conta</option>
          {#each contas as c (c.id)}<option value={c.id}>{c.nome}</option>{/each}
        </select>
      </div>
      <div class="par">
        {#if editando}
          <div>
            <label class="lbl" for="rap">Aplicar mudança a partir de</label>
            <select class="inp" id="rap" bind:value={fAPartir}>
              {#each mesesFuturos as m}<option value={m}>{fmtCompetencia(m)}</option>{/each}
            </select>
          </div>
        {:else}
          <div><label class="lbl" for="ri">Primeiro mês</label><input class="inp" id="ri" type="month" bind:value={fInicio} required /></div>
        {/if}
        <div>
          <label class="lbl" for="rf">Até</label>
          <div class="ate">
            <label class="check"><input type="checkbox" bind:checked={fSemFim} /> Sem fim</label>
            {#if !fSemFim}<input class="inp" id="rf" type="month" bind:value={fFim} />{/if}
          </div>
        </div>
      </div>
      {#if editando}<div class="nota">Meses passados e valores já ajustados à mão não mudam.</div>{/if}
      {#if msg}<div class="erro" role="alert">{msg}</div>{/if}
      {#if editando}
        <div class="acoes-form secundarias">
          {#if editando.situacao === 'pausada'}
            <button class="btn link" type="button" onclick={() => acao('reativar')}>Reativar</button>
          {:else if editando.situacao === 'ativa'}
            <button class="btn link" type="button" onclick={() => acao('pausar')}>Pausar</button>
            <button class="btn link" type="button" onclick={() => acao('encerrar')}>Encerrar neste mês</button>
          {/if}
          <button class="btn link" type="button" onclick={() => onfluxo(mesAtual)}>Ver no fluxo</button>
          <span class="espaco"></span>
          {#if confirmarExcluir}
            <button class="btn link perigo" type="button" onclick={excluir}>Confirmar exclusão</button>
          {:else}
            <button class="btn link perigo" type="button" onclick={() => (confirmarExcluir = true)}>Excluir</button>
          {/if}
        </div>
        {#if confirmarExcluir}<div class="nota">Remove os meses previstos. Lançamentos passados e ajustados ficam no fluxo.</div>{/if}
      {/if}
      <button type="submit" hidden aria-hidden="true"></button>
    </form>
    {#snippet rodape()}
      <span class="espaco"></span>
      <button class="btn" onclick={() => (aberto = false)}>Cancelar</button>
      <button class="btn primario" onclick={salvar}>Salvar</button>
    {/snippet}
  </Modal>
{/if}


<style>
  .layout { display: flex; gap: 16px; flex-wrap: wrap; align-items: flex-start; }
  .tabela { flex: 1 1 100%; min-width: 0; }
  .form { display: flex; flex-direction: column; gap: 14px; padding: 12px 0; }
  .sem-pad { padding: 0; overflow: hidden; gap: 0; }
  .sub { display: block; font-size: 12px; font-weight: 400; color: var(--texto-3); }
  .inativa td, .inativa th { color: var(--texto-3); }
  .sel td, .sel th { background: var(--selecao); }
  .tag { font-size: 12px; color: var(--texto-2); background: var(--realce); padding: 3px 8px; border-radius: 2px; }
  .tag.ok { color: var(--ok-texto); background: var(--ok-fundo); }
  .inp { height: 40px; border: 1px solid var(--borda-campo); border-radius: 2px; padding: 0 10px; font-size: 14px; background: var(--superficie); width: 100%; box-sizing: border-box; }
  .par { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  .check { display: flex; align-items: center; gap: 8px; font-size: 14px; }
  .ate { display: flex; align-items: center; gap: 10px; min-height: 40px; }
  .ate .inp { flex: 1; min-width: 0; }
  .tipo { align-self: flex-start; }
  .tipo button { min-width: 88px; min-height: 34px; }
  .acoes-form { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
  .secundarias { border-top: 1px solid var(--linha); padding-top: 12px; gap: 16px; }
  .espaco { flex: 1; }
  .perigo { color: var(--erro); }
  .vazio { color: var(--texto-3); text-align: center; padding: 24px; }
</style>
