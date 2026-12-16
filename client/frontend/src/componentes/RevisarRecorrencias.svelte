<script lang="ts">
  import { fmtNum } from '../lib/dinheiro'
  import { fmtCompetencia } from '../lib/fluxo'
  import type { RecImportada, Revisao } from '../lib/importacao'

  // Revisão em lote das recorrências sugeridas pela importação: manter (com o dia do mês) ou descartar.
  let { criadas, ocupado = false, onaplicar }: {
    criadas: RecImportada[]
    ocupado?: boolean
    onaplicar: (rev: Record<string, Revisao>) => void
  } = $props()

  let rev = $state<Record<string, Revisao>>({})
  $effect.pre(() => {
    rev = Object.fromEntries(criadas.map((c) => [c.chave, { manter: true, dia: c.dia }]))
  })

  const mantidas = $derived(Object.values(rev).filter((r) => r.manter).length)
  const alteradas = $derived(criadas.filter((c) => rev[c.chave] && (!rev[c.chave].manter || rev[c.chave].dia !== c.dia)).length)
  const diasValidos = $derived(Object.values(rev).every((r) => !r.manter || (Number.isInteger(r.dia) && r.dia >= 1 && r.dia <= 31)))

  function todas(manter: boolean) {
    for (const k in rev) rev[k].manter = manter
  }
</script>

<div class="revisao">
  <div class="cab">
    <div>
      <div class="k">Revisar recorrências sugeridas</div>
      <div class="nota">{`${mantidas} de ${criadas.length} mantidas. Descartadas viram lançamentos avulsos nos meses da planilha e deixam de ser geradas nos próximos meses. A planilha não informa o dia do mês: ajuste quando souber.`}</div>
    </div>
    <div class="acoes">
      <button class="btn pequeno" onclick={() => todas(true)} disabled={ocupado}>Manter todas</button>
      <button class="btn pequeno" onclick={() => todas(false)} disabled={ocupado}>Descartar todas</button>
    </div>
  </div>
  <table class="t">
    <thead>
      <tr><th scope="col">Manter</th><th scope="col">Descrição</th><th scope="col" class="num">Valor atual</th><th scope="col">Desde</th><th scope="col" class="num">Meses</th><th scope="col">Dia do mês</th></tr>
    </thead>
    <tbody>
      {#each criadas as c (c.chave)}
        {#if rev[c.chave]}
          <tr class:fora={!rev[c.chave].manter}>
            <td><input type="checkbox" aria-label={`Manter ${c.descricao}`} bind:checked={rev[c.chave].manter} disabled={ocupado} /></td>
            <th scope="row">{c.descricao}{#if c.variavel}<span class="tag">variável</span>{/if}</th>
            <td class="num">{fmtNum(c.valor)}</td>
            <td>{fmtCompetencia(c.inicio)}</td>
            <td class="num">{c.meses}</td>
            <td><input class="inp dia" type="number" min="1" max="31" aria-label={`Dia de ${c.descricao}`} bind:value={rev[c.chave].dia} disabled={ocupado || !rev[c.chave].manter} /></td>
          </tr>
        {/if}
      {/each}
    </tbody>
  </table>
  <div class="acoes fim">
    {#if !diasValidos}<span class="erro">Use um dia entre 1 e 31.</span>{/if}
    <button class="btn primario" onclick={() => onaplicar($state.snapshot(rev))} disabled={ocupado || alteradas === 0 || !diasValidos}>
      {ocupado ? 'Aplicando…' : alteradas ? `Aplicar revisão (${alteradas})` : 'Nada a alterar'}
    </button>
  </div>
</div>

<style>
  .revisao { display: flex; flex-direction: column; gap: 12px; border-top: 1px solid var(--linha); padding-top: 16px; }
  .cab { display: flex; justify-content: space-between; gap: 12px; flex-wrap: wrap; align-items: flex-end; }
  .acoes { display: flex; gap: 8px; flex-wrap: wrap; align-items: center; }
  .acoes.fim { justify-content: flex-end; }
  .dia { width: 72px; height: 34px; font-size: 14px; }
  tr.fora th, tr.fora td { color: var(--texto-3); }
  tr.fora th { text-decoration: line-through; }
  .tag { margin-left: 8px; font-size: 11px; color: var(--texto-2); background: var(--realce); padding: 2px 6px; border-radius: 2px; }
</style>
