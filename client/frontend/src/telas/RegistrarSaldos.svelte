<script lang="ts">
  import { onMount } from 'svelte'
  import Modal from '../componentes/Modal.svelte'
  import { api, erroApi } from '../lib/api'
  import { grupo, type Conta, type Cotacao } from '../lib/contas'
  import { fmtMoeda, fmtNum, fmtVar, parseDinheiro, fmtCotacao } from '../lib/dinheiro'
  import { fmtDiaMes, hojeISO } from '../lib/formato'

  let { onfechar, onsalvo }: { onfechar: () => void; onsalvo: () => void } = $props()

  let contas = $state<Conta[]>([])
  let cotacao = $state<Cotacao | null>(null)
  let textos = $state<Record<number, string>>({})
  let data = $state(hojeISO())
  let erro = $state('')
  let salvando = $state(false)

  onMount(async () => {
    try {
      const r = await api.req<{ contas: Conta[]; cotacao_usd: Cotacao | null }>('GET', '/api/contas')
      // VA/VR tem o saldo calculado pelo fluxo (FIN-0007).
      contas = r.contas.filter((c) => c.tipo !== 'beneficio')
      cotacao = r.cotacao_usd
    } catch (e) {
      erro = erroApi(e).message
    }
  })

  const novo = (c: Conta) => {
    const t = textos[c.id]?.trim()
    return t ? parseDinheiro(t) : undefined // undefined = em branco
  }
  const invalido = (c: Conta) => novo(c) === null

  function totalGrupo(g: 'liquido' | 'nao_liquido', comNovos: boolean): number {
    return contas
      .filter((c) => grupo(c) === g && c.soma_total)
      .reduce((s, c) => {
        const n = comNovos ? novo(c) : undefined
        return s + (typeof n === 'number' ? n : (c.saldo ?? 0))
      }, 0)
  }

  const liquidoNovo = $derived(totalGrupo('liquido', true))
  const liquidoAntes = $derived(totalGrupo('liquido', false))
  const naoLiquidoNovo = $derived(totalGrupo('nao_liquido', true))
  const naoLiquidoAntes = $derived(totalGrupo('nao_liquido', false))
  const temInvalido = $derived(contas.some(invalido))
  const itens = $derived(contas.flatMap((c) => {
    const n = novo(c)
    return typeof n === 'number' ? [{ conta_id: c.id, valor: n }] : []
  }))

  async function salvar() {
    if (temInvalido || !itens.length) return
    salvando = true
    erro = ''
    try {
      await api.req('POST', '/api/saldos', { data, saldos: itens })
      onsalvo()
    } catch (e) {
      erro = erroApi(e).message
    }
    salvando = false
  }
</script>

<Modal titulo="Registrar saldos" {onfechar}>
  {#snippet cabecalho()}
    <label class="data">Data <input type="date" bind:value={data} max={hojeISO()} /></label>
  {/snippet}

  <table class="t">
    <thead>
      <tr><th scope="col">Conta</th><th scope="col" class="num">Saldo anterior</th><th scope="col" class="num campo">Novo saldo</th><th scope="col" class="num">Diferença</th></tr>
    </thead>
    <tbody>
      {#each contas as c (c.id)}
        {@const n = novo(c)}
        {@const dif = typeof n === 'number' && c.saldo !== null ? n - c.saldo : typeof n === 'number' ? n : null}
        <tr>
          <th scope="row">
            <div>{c.nome}</div>
            {#if c.moeda === 'USD' && cotacao}<div class="sub">PTAX de {fmtDiaMes(cotacao.data)}: {fmtCotacao(cotacao.valor_e4)} (BCB)</div>{/if}
          </th>
          <td class="num">{c.saldo === null ? '—' : c.moeda === 'USD' ? fmtMoeda(c.saldo, 'USD') : fmtNum(c.saldo)}</td>
          <td class="campo">
            <input class="inp" class:invalido={invalido(c)} aria-label="Novo saldo {c.nome}" aria-invalid={invalido(c) || undefined} inputmode="decimal"
              placeholder={c.saldo === null ? '0,00' : c.moeda === 'USD' ? fmtMoeda(c.saldo, 'USD') : fmtNum(c.saldo)} bind:value={textos[c.id]} />
          </td>
          <td class="num" class:pos={dif !== null && dif > 0} class:neg={dif !== null && dif < 0}>{dif === null ? '—' : fmtVar(dif)}</td>
        </tr>
      {/each}
    </tbody>
  </table>
  <div class="totais">
    <div>Total líquido: <strong>{fmtMoeda(liquidoNovo)}</strong>{#if liquidoNovo !== liquidoAntes}&nbsp;<span class:pos={liquidoNovo > liquidoAntes} class:neg={liquidoNovo < liquidoAntes}>({fmtVar(liquidoNovo - liquidoAntes)})</span>{/if}</div>
    <div>Total não-líquido: <strong>{fmtMoeda(naoLiquidoNovo)}</strong>{#if naoLiquidoNovo !== naoLiquidoAntes}&nbsp;<span>({fmtVar(naoLiquidoNovo - naoLiquidoAntes)})</span>{/if}</div>
  </div>

  {#snippet rodape()}
    <span class="nota dica">Campo em branco mantém o saldo anterior. Tab passa para a próxima conta.</span>
    {#if erro}<span class="erro" role="alert">{erro}</span>{/if}
    {#if temInvalido}<span class="erro">Há valores inválidos.</span>{/if}
    <button class="btn" onclick={onfechar}>Cancelar</button>
    <button class="btn primario" onclick={salvar} disabled={salvando || temInvalido || !itens.length}>{salvando ? 'Salvando…' : 'Salvar saldos'}</button>
  {/snippet}
</Modal>

<style>
  .data { display: flex; align-items: center; gap: 8px; font-size: 14px; color: var(--texto-2); }
  .data input { height: 36px; border: 1px solid var(--borda-campo); border-radius: 2px; padding: 0 8px; font: inherit; }
  .sub { font-size: 12px; color: var(--texto-3); font-weight: 400; }
  .campo { width: 180px; }
  .campo .inp { height: 36px; border: 1px solid var(--borda-campo); border-radius: 2px; padding: 0 10px; font-size: 14px; text-align: right; }
  .campo .inp.invalido { border-color: var(--erro); }
  .totais { display: flex; gap: 24px; flex-wrap: wrap; justify-content: flex-end; padding: 14px 12px; font-size: 14px; }
  .totais strong { font-weight: 600; }
  .dica { flex: 1; }
</style>
