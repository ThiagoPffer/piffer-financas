<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import Modal from '../componentes/Modal.svelte'
  import { api, erroApi } from '../lib/api'
  import type { Conta } from '../lib/contas'
  import { fmtNum, parseDinheiro } from '../lib/dinheiro'
  import type { Lancamento } from '../lib/fluxo'
  import { hojeISO } from '../lib/formato'

  let { lancamento = null, competenciaPadrao, onfechar, onsalvo }: {
    lancamento?: Lancamento | null
    competenciaPadrao?: string
    onfechar: () => void
    onsalvo: () => void
  } = $props()

  /** Data padrão: hoje, se estiver na competência; senão o dia 1 dela. */
  function dataPadrao(): string {
    const h = hojeISO()
    const c = untrack(() => competenciaPadrao)
    if (!c || h.startsWith(c)) return h
    return c + '-01'
  }

  // Valores iniciais do formulário (o modal é recriado a cada abertura).
  const l0 = untrack(() => lancamento)
  const compInicial = untrack(() => competenciaPadrao)
  let entrada = $state(l0 ? l0.valor > 0 : false)
  let descricao = $state(l0?.descricao ?? '')
  let valorTxt = $state(l0 ? fmtNum(Math.abs(l0.valor)) : '')
  let data = $state(l0?.data ?? dataPadrao())
  let comp = $state(l0?.competencia ?? (compInicial || dataPadrao().slice(0, 7)))
  let compManual = $state(!!l0 && l0.competencia !== l0.data.slice(0, 7))
  let contaId = $state<number | null>(l0?.conta_id ?? null)
  let contas = $state<Conta[]>([])
  let erro = $state('')
  let salvando = $state(false)
  let confirmar = $state(false)
  let campoDesc = $state<HTMLInputElement>()
  // "Repetir todo mês": cria uma recorrência em vez de um lançamento avulso.
  let repetir = $state(false)
  let dia = $state(Number((l0?.data ?? dataPadrao()).slice(8, 10)))
  let diaManual = $state(false)
  let semFim = $state(true)
  let ate = $state('')

  onMount(async () => {
    try {
      contas = (await api.req<{ contas: Conta[] }>('GET', '/api/contas')).contas
    } catch (e) {
      erro = erroApi(e).message
    }
  })

  // A competência acompanha a data até ser escolhida à mão.
  $effect(() => {
    if (!compManual && /^\d{4}-\d{2}-\d{2}$/.test(data)) comp = data.slice(0, 7)
  })

  $effect(() => {
    if (!diaManual && /^\d{4}-\d{2}-\d{2}$/.test(data)) dia = Number(data.slice(8, 10))
  })

  const beneficio = $derived(contas.find((c) => c.id === contaId)?.tipo === 'beneficio')

  async function salvar(continuar: boolean) {
    erro = ''
    const v = parseDinheiro(valorTxt)
    if (v === null || v === 0) {
      erro = 'Informe um valor válido.'
      return
    }
    const corpo = { descricao, valor: (entrada ? 1 : -1) * Math.abs(v), data, competencia: comp, conta_id: contaId }
    if (repetir && !semFim && !ate) {
      erro = 'Escolha até quando repetir, ou marque "Sem fim".'
      return
    }
    salvando = true
    try {
      if (repetir && !lancamento) {
        await api.req('POST', '/api/recorrencias', {
          descricao, valor: corpo.valor, conta_id: contaId, dia, inicio: comp, fim: semFim ? null : ate,
        })
      } else if (lancamento) await api.req('PUT', `/api/lancamentos/${lancamento.id}`, corpo)
      else await api.req('POST', '/api/lancamentos', corpo)
      if (continuar) {
        descricao = valorTxt = ''
        campoDesc?.focus()
      } else {
        onsalvo()
      }
    } catch (e) {
      erro = erroApi(e).message
    }
    salvando = false
  }

  async function excluir() {
    if (!lancamento) return
    try {
      await api.req('DELETE', `/api/lancamentos/${lancamento.id}`)
      onsalvo()
    } catch (e) {
      erro = erroApi(e).message
    }
  }
</script>

<Modal titulo={lancamento ? 'Editar lançamento' : 'Novo lançamento'} {onfechar} largura={560}>
  <form class="form" onsubmit={(e) => { e.preventDefault(); salvar(false) }}>
    <div class="seg tipo" role="group" aria-label="Tipo">
      <button type="button" aria-pressed={!entrada} onclick={() => (entrada = false)}>Saída</button>
      <button type="button" aria-pressed={entrada} onclick={() => (entrada = true)}>Entrada</button>
    </div>
    <div><label class="lbl" for="d">Descrição</label><input class="inp" id="d" placeholder="Ex.: Celesc" bind:value={descricao} bind:this={campoDesc} required /></div>
    <div class="grade">
      <div><label class="lbl" for="v">Valor</label><input class="inp" id="v" inputmode="decimal" placeholder="R$ 0,00" bind:value={valorTxt} required /></div>
      <div><label class="lbl" for="dt">Data</label><input class="inp" id="dt" type="date" bind:value={data} required /></div>
      <div><label class="lbl" for="cp">Competência</label><input class="inp" id="cp" type="month" bind:value={comp} oninput={() => (compManual = true)} required /></div>
      <div>
        <label class="lbl" for="ct">Conta</label>
        <select class="inp" id="ct" bind:value={contaId}>
          <option value={null}>Sem conta</option>
          {#each contas as c (c.id)}<option value={c.id}>{c.nome}</option>{/each}
        </select>
      </div>
    </div>
    {#if !lancamento}
      <label class="check"><input type="checkbox" bind:checked={repetir} /> Repetir todo mês (vira recorrência)</label>
      {#if repetir}
        <div class="grade">
          <div><label class="lbl" for="dia">Dia do mês</label><input class="inp" id="dia" type="number" min="1" max="31" bind:value={dia} oninput={() => (diaManual = true)} required /></div>
          <div>
            <label class="lbl" for="ate">Até</label>
            <div class="ate">
              <label class="check"><input type="checkbox" bind:checked={semFim} /> Sem fim</label>
              {#if !semFim}<input class="inp" id="ate" type="month" min={comp} bind:value={ate} />{/if}
            </div>
          </div>
        </div>
        <div class="nota">Os meses seguintes aparecem como previstos e podem ser ajustados um a um.</div>
      {/if}
    {:else if lancamento.recorrencia_id}
      <div class="nota">Gerado por recorrência{lancamento.ajustado ? ', já ajustado neste mês' : ''}. Mudar aqui altera só este mês; para os próximos, use Recorrências.</div>
    {/if}
    <div class="nota">{beneficio ? 'Conta de benefício: o lançamento vai para o bloco VA/VR, fora do TOTAL do mês.' : 'Lançamentos em conta de benefício (VA/VR) ficam fora do TOTAL do mês.'}</div>
    {#if erro}<div class="erro" role="alert">{erro}</div>{/if}
    <button type="submit" hidden aria-hidden="true"></button>
  </form>

  {#snippet rodape()}
    {#if lancamento}
      {#if confirmar}
        <button class="btn link perigo" onclick={excluir}>Confirmar exclusão</button>
        <button class="btn link" onclick={() => (confirmar = false)}>Cancelar</button>
      {:else}
        <button class="btn link perigo" onclick={() => (confirmar = true)}>Excluir</button>
      {/if}
    {/if}
    <span class="espaco"></span>
    <button class="btn" onclick={onfechar}>Cancelar</button>
    {#if !lancamento}<button class="btn" onclick={() => salvar(true)} disabled={salvando}>Salvar e novo</button>{/if}
    <button class="btn primario" onclick={() => salvar(false)} disabled={salvando}>Salvar</button>
  {/snippet}
</Modal>

<style>
  .form { display: flex; flex-direction: column; gap: 16px; padding: 12px 0; }
  .inp { height: 40px; border: 1px solid var(--borda-campo); border-radius: 2px; padding: 0 10px; font-size: 14px; background: var(--superficie); }
  .grade { display: grid; grid-template-columns: 1fr 1fr; gap: 14px; }
  .tipo { align-self: flex-start; }
  .tipo button { min-width: 96px; min-height: 36px; }
  .espaco { flex: 1; }
  .perigo { color: var(--erro); }
  .check { display: flex; align-items: center; gap: 8px; font-size: 14px; }
  .ate { display: flex; align-items: center; gap: 12px; min-height: 40px; }
  .ate .inp { flex: 1; min-width: 0; }
</style>
