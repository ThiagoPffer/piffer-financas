<script lang="ts">
  import { fmtNum } from '../lib/dinheiro'
  import { fmtCompetencia } from '../lib/fluxo'
  import type { Resultado } from '../lib/importacao'

  // Resumo de uma importação: contadores, conferência do TOTAL e avisos da leitura.
  let { resultado, onfluxo }: { resultado: Resultado; onfluxo: (competencia: string) => void } = $props()
</script>

<ul class="resumo">
  <li>{`${resultado.saldos} registros de saldo em ${resultado.contas} contas · ${resultado.contas_criadas} contas criadas no cadastro`}</li>
  <li>{`${resultado.lancamentos} lançamentos e ${resultado.recorrencias} recorrências`}</li>
  <li>{`${resultado.compras} compras no cartão (${resultado.cartoes_criados} cartões novos)`}</li>
</ul>
{#if resultado.divergencias.length === 0}
  <div class="sucesso">{`TOTAL conferido em ${resultado.meses_conferidos} meses: igual à planilha.`}</div>
{:else}
  <div class="aviso">
    <strong>{`${resultado.divergencias.length} de ${resultado.meses_conferidos} meses com TOTAL diferente da planilha`}</strong>
    <table class="t">
      <thead><tr><th scope="col">Mês</th><th scope="col" class="num">Planilha</th><th scope="col" class="num">Sistema</th><th scope="col" class="num">Diferença</th><th scope="col"></th></tr></thead>
      <tbody>
        {#each resultado.divergencias as d (d.competencia)}
          <tr><th scope="row">{fmtCompetencia(d.competencia)}</th><td class="num">{fmtNum(d.planilha)}</td><td class="num">{fmtNum(d.sistema)}</td>
            <td class="num">{fmtNum(d.sistema - d.planilha)}</td>
            <td><button class="btn link" onclick={() => onfluxo(d.competencia)}>Abrir</button></td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
{#if resultado.avisos?.length}
  <div class="avisos">
    <div class="k">Avisos da leitura</div>
    <ul>{#each resultado.avisos as a}<li>{a}</li>{/each}</ul>
  </div>
{/if}

<style>
  .resumo { margin: 0; padding-left: 18px; font-size: 14px; line-height: 1.8; }
  .aviso { background: var(--aviso-fundo); border: 1px solid var(--aviso-borda); border-radius: 4px; padding: 12px 16px; font-size: 14px; display: flex; flex-direction: column; gap: 8px; }
  .avisos { display: flex; flex-direction: column; gap: 6px; }
  .avisos ul { margin: 0; padding-left: 18px; font-size: 13px; color: var(--texto-2); line-height: 1.6; }
</style>
