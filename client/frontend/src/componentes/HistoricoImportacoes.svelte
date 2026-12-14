<script lang="ts">
  import { onMount } from 'svelte'
  import { api, erroApi } from '../lib/api'
  import { fmtCompetencia } from '../lib/fluxo'
  import { fmtDataHora, nomeOrigemImportacao, type Historico } from '../lib/importacao'
  import ResultadoImportacao from './ResultadoImportacao.svelte'

  // Lista das importações (assistente e sincronização), com o detalhe de cada uma.
  let { onfluxo, inicial = null }: { onfluxo: (competencia: string) => void; inicial?: number | null } = $props()

  let lista = $state<Historico[] | null>(null)
  let detalhe = $state<Historico | null>(null)
  let erro = $state('')

  onMount(async () => {
    try {
      lista = await api.req<Historico[]>('GET', '/api/importacao/historico')
      const id = inicial ?? lista[0]?.id
      if (id) await abrir(id)
    } catch (e) {
      erro = erroApi(e).message
    }
  })

  async function abrir(id: number) {
    erro = ''
    try {
      detalhe = await api.req<Historico>('GET', `/api/importacao/historico/${id}`)
    } catch (e) {
      erro = erroApi(e).message
    }
  }

  const periodo = (h: Historico) => (h.inicio ? `${fmtCompetencia(h.inicio)} a ${fmtCompetencia(h.fim)}` : '—')
</script>

{#if erro}<div class="erro" role="alert">{erro}</div>{/if}

{#if lista && lista.length === 0}
  <div class="card"><p class="vazio">Nenhuma importação registrada ainda.</p></div>
{:else if lista}
  <div class="grade">
    <div class="card sem-pad">
      <table class="t">
        <thead><tr><th scope="col">Data e hora</th><th scope="col">Origem</th><th scope="col">Período</th><th scope="col" class="num">Divergências</th></tr></thead>
        <tbody>
          {#each lista as h (h.id)}
            <tr class="clicavel" class:sel={detalhe?.id === h.id} onclick={() => abrir(h.id)}>
              <th scope="row"><button class="btn link" onclick={(e) => { e.stopPropagation(); abrir(h.id) }}>{fmtDataHora(h.criado_em)}</button></th>
              <td>{nomeOrigemImportacao[h.origem] ?? h.origem}{#if h.arquivo}<span class="sub">{h.arquivo}</span>{/if}</td>
              <td>{periodo(h)}</td>
              <td class="num">{#if h.divergencias}<span class="tag alerta">{h.divergencias}</span>{:else}<span class="tag ok">0</span>{/if}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>

    {#if detalhe?.resultado}
      <div class="card">
        <div>
          <div class="k">{`Importação de ${fmtDataHora(detalhe.criado_em)}`}</div>
          <div class="nota">
            {`${nomeOrigemImportacao[detalhe.origem] ?? detalhe.origem}${detalhe.arquivo ? ` · ${detalhe.arquivo}` : ''} · ${periodo(detalhe)}`}
            {detalhe.substituiu ? ' · substituiu a importação anterior' : ''}
          </div>
        </div>
        <ResultadoImportacao resultado={detalhe.resultado} {onfluxo} />
      </div>
    {/if}
  </div>
{/if}

<style>
  .grade { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr); gap: 16px; align-items: start; }
  @media (max-width: 1000px) { .grade { grid-template-columns: 1fr; } }
  .sem-pad { padding: 0; overflow: hidden; gap: 0; }
  .clicavel { cursor: pointer; }
  .t th[scope="row"], .t td:nth-child(3) { white-space: nowrap; }
  tr.sel > th, tr.sel > td { background: var(--selecao); }
  .sub { display: block; font-size: 12px; color: var(--texto-3); }
  .tag { font-size: 12px; padding: 3px 8px; border-radius: 2px; }
  .tag.ok { color: var(--ok-texto); background: var(--ok-fundo); }
  .tag.alerta { background: var(--aviso-fundo); border: 1px solid var(--aviso-borda); color: var(--texto); }
  .vazio { color: var(--texto-3); text-align: center; padding: 24px; margin: 0; }
</style>
