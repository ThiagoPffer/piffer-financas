<script lang="ts">
  import { onMount } from 'svelte'
  import { api, erroApi } from '../lib/api'
  import { grupo, descricaoTipo, type Conta, type Cotacao, type TipoConta, type Grupo } from '../lib/contas'
  import { fmtMoeda, parseDinheiro, fmtCotacao } from '../lib/dinheiro'
  import { fmtData, fmtDiaMes } from '../lib/formato'
  import type { Tela } from '../lib/telas'
  import ContaHistorico from './ContaHistorico.svelte'

  let { onregistrar, onabrir, recarregar = 0 }: {
    onregistrar: () => void
    onabrir: (t: Tela) => void
    recarregar?: number
  } = $props()

  let contas = $state<Conta[]>([])
  let cotacao = $state<Cotacao | null>(null)
  let arquivadas = $state(false)
  let erro = $state('')
  let aberta = $state<number | null>(null)

  // Nova conta
  let nome = $state('')
  let tipo = $state<TipoConta>('corrente')
  let moeda = $state<'BRL' | 'USD'>('BRL')
  let saldoTxt = $state('')
  let soma = $state(true)
  let msgNova = $state<{ ok: boolean; texto: string } | null>(null)
  let campoNome = $state<HTMLInputElement>()

  async function carregar() {
    try {
      const r = await api.req<{ contas: Conta[]; cotacao_usd: Cotacao | null }>('GET', '/api/contas' + (arquivadas ? '?arquivadas=1' : ''))
      contas = r.contas
      cotacao = r.cotacao_usd
      erro = ''
    } catch (e) {
      erro = erroApi(e).message
    }
  }

  const ultimaData = $derived(contas.map((c) => c.data_saldo ?? '').sort().at(-1))
  const doGrupo = (g: Grupo) => contas.filter((c) => grupo(c) === g)
  const total = (g: Grupo) => doGrupo(g).filter((c) => c.soma_total && !c.arquivada_em).reduce((s, c) => s + (c.saldo ?? 0), 0)

  async function criar(e: SubmitEvent) {
    e.preventDefault()
    msgNova = null
    const saldo = saldoTxt.trim() ? parseDinheiro(saldoTxt) : undefined
    if (saldo === null) {
      msgNova = { ok: false, texto: 'Saldo inicial inválido.' }
      return
    }
    try {
      await api.req('POST', '/api/contas', { nome, tipo, moeda: tipo === 'beneficio' ? 'BRL' : moeda, soma_total: soma, saldo_inicial: saldo })
      msgNova = { ok: true, texto: `Conta "${nome}" criada.` }
      nome = saldoTxt = ''
      tipo = 'corrente'
      moeda = 'BRL'
      soma = true
      await carregar()
    } catch (ex) {
      msgNova = { ok: false, texto: erroApi(ex).message }
    }
  }

  $effect(() => {
    recarregar
    arquivadas
    carregar()
  })

  onMount(() => {
    if (location.hash === '#nova') campoNome?.focus()
  })
</script>

{#if aberta !== null}
  <ContaHistorico contaId={aberta} onvoltar={() => { aberta = null; carregar() }} {onregistrar} {recarregar} />
{:else}
  <div class="cabecalho">
    <div>
      <h1>Contas e saldos</h1>
      <div class="sub">{ultimaData ? `Saldos registrados em ${fmtData(ultimaData)}` : 'Nenhum saldo registrado ainda'}</div>
    </div>
    <div class="acoes">
      <button class="btn" onclick={() => campoNome?.focus()}>+ Nova conta</button>
      <button class="btn primario" onclick={onregistrar} disabled={!contas.length}>Registrar saldos</button>
    </div>
  </div>
  {#if erro}<div class="erro" role="alert">{erro}</div>{/if}

  <div class="layout">
    <div class="grupos">
      {#snippet tabela(titulo: string, g: Grupo, rotuloTotal?: string)}
        {@const lista = doGrupo(g)}
        {#if lista.length || g !== 'outros'}
          <div class="card sem-pad">
            <div class="k titulo">{titulo}</div>
            <table class="t fixa">
              <colgroup><col style="width: 34%" /><col style="width: 22%" /><col style="width: 26%" /><col style="width: 18%" /></colgroup>
              <thead><tr><th scope="col">Conta</th><th scope="col">Tipo</th><th scope="col" class="num">Saldo</th><th scope="col">Ação</th></tr></thead>
              <tbody>
                {#each lista as c (c.id)}
                  <tr class:arquivada={c.arquivada_em}>
                    <th scope="row">{c.nome}{#if c.arquivada_em} <span class="tag">arquivada</span>{/if}{#if !c.soma_total} <span class="tag">fora do total</span>{/if}</th>
                    <td>{descricaoTipo(c)}</td>
                    <td class="num">
                      {#if c.moeda === 'USD'}
                        <div>{fmtMoeda(c.saldo, 'USD')}</div>
                        {#if c.saldo_brl !== undefined && cotacao}<div class="conv">≈ {fmtMoeda(c.saldo_brl)} (PTAX {fmtDiaMes(cotacao.data)})</div>{:else if c.saldo !== null}<div class="conv">sem cotação</div>{/if}
                      {:else}
                        {fmtMoeda(c.saldo)}
                      {/if}
                    </td>
                    <td>
                      {#if c.tipo === 'beneficio'}
                        <button class="btn link" onclick={() => onabrir('fluxo')}>Ver no fluxo</button>
                      {:else}
                        <button class="btn link" onclick={() => (aberta = c.id)}>Histórico</button>
                      {/if}
                    </td>
                  </tr>
                {:else}
                  <tr><td colspan="4" class="vazio">Nenhuma conta neste grupo.</td></tr>
                {/each}
              </tbody>
              {#if rotuloTotal}
                <tfoot><tr><th scope="row">{rotuloTotal}</th><td></td><td class="num">{fmtMoeda(total(g))}</td><td></td></tr></tfoot>
              {/if}
            </table>
          </div>
        {/if}
      {/snippet}
      {@render tabela('Líquido', 'liquido', 'Total líquido')}
      {@render tabela('Não-líquido', 'nao_liquido', 'Total não-líquido')}
      {@render tabela('Moeda estrangeira e benefícios', 'outros')}
      <label class="arq"><input type="checkbox" bind:checked={arquivadas} /> Mostrar contas arquivadas</label>
    </div>

    <form id="nova" class="card nova" onsubmit={criar}>
      <div class="k">Nova conta</div>
      <div><label class="lbl" for="cn">Nome</label><input class="inp" id="cn" placeholder="Ex.: Nubank" bind:value={nome} bind:this={campoNome} required /></div>
      <div>
        <label class="lbl" for="ct">Tipo</label>
        <select class="inp" id="ct" bind:value={tipo}>
          <option value="corrente">Corrente</option>
          <option value="investimento">Investimento</option>
          <option value="nao_liquido">Não-líquido</option>
          <option value="beneficio">Benefício (VA/VR)</option>
        </select>
      </div>
      {#if tipo !== 'beneficio'}
        <div>
          <label class="lbl" for="cm">Moeda</label>
          <select class="inp" id="cm" bind:value={moeda}>
            <option value="BRL">BRL</option>
            <option value="USD">USD (converte pela PTAX)</option>
          </select>
        </div>
      {/if}
      <div><label class="lbl" for="cs">Saldo inicial</label><input class="inp" id="cs" inputmode="decimal" placeholder={moeda === 'USD' && tipo !== 'beneficio' ? 'US$ 0,00' : 'R$ 0,00'} bind:value={saldoTxt} /></div>
      <label class="check"><input type="checkbox" bind:checked={soma} /> Somar no total do grupo</label>
      <div class="acoes-form"><button class="btn primario" type="submit">Salvar</button><button class="btn" type="reset" onclick={() => (msgNova = null)}>Cancelar</button></div>
      {#if msgNova}<div class={msgNova.ok ? 'sucesso' : 'erro'} role="status">{msgNova.texto}</div>{/if}
      <div class="nota">{'Contas com histórico não são excluídas, só arquivadas.' + (cotacao ? ` Dólar pela PTAX de ${fmtDiaMes(cotacao.data)}: ${fmtCotacao(cotacao.valor_e4)}.` : '')}</div>
    </form>
  </div>
{/if}

<style>
  .layout { display: flex; flex-wrap: wrap; gap: 16px; align-items: flex-start; }
  .grupos { flex: 3 1 560px; display: flex; flex-direction: column; gap: 16px; min-width: 0; }
  .sem-pad { padding: 0; overflow: hidden; gap: 0; }
  .titulo { padding: 14px 16px 10px; }
  .nova { flex: 1 1 280px; position: sticky; top: 0; gap: 14px; }
  .nova .inp { height: 40px; border: 1px solid var(--borda-campo); border-radius: 2px; padding: 0 10px; font-size: 14px; background: var(--superficie); }
  .check, .arq { display: flex; gap: 8px; align-items: center; font-size: 13px; color: var(--texto-2); }
  .acoes-form { display: flex; gap: 8px; }
  .conv { font-size: 12px; color: var(--texto-3); }
  .tag { font-size: 11px; font-weight: 500; color: var(--texto-3); background: var(--realce); padding: 2px 6px; border-radius: 2px; margin-left: 4px; }
  .arquivada th, .arquivada td { color: var(--texto-3); }
  .vazio { color: var(--texto-3); font-size: 13px; }
</style>
