<script lang="ts">
  import Grafico from '../componentes/Grafico.svelte'
  import { api, erroApi } from '../lib/api'
  import type { Patrimonio } from '../lib/contas'
  import { fmtMoeda, fmtPct, fmtCotacao } from '../lib/dinheiro'
  import { diasDesde, fmtMesCurto, nomeMes } from '../lib/formato'

  let { login, onregistrar, recarregar = 0 }: { login: string; onregistrar: () => void; recarregar?: number } = $props()

  /** A partir de quantos dias sem registro o aviso aparece. */
  const DIAS_AVISO = 7

  let p = $state<Patrimonio | null>(null)
  let erro = $state('')

  $effect(() => {
    recarregar
    api.req<Patrimonio>('GET', '/api/patrimonio')
      .then((r) => { p = r; erro = '' })
      .catch((e) => (erro = erroApi(e).message))
  })

  const hoje = new Date()
  const saudacao = $derived(`Olá, ${login} · ${nomeMes(hoje.getMonth())} de ${hoje.getFullYear()}`)
  const varMes = $derived(p && p.mes_anterior.liquido ? (p.atual.liquido - p.mes_anterior.liquido) / Math.abs(p.mes_anterior.liquido) : null)
  const dias = $derived(p?.atual.ultimo_registro ? diasDesde(p.atual.ultimo_registro) : null)
</script>

<section class="faixa">
  <div class="linha">
    <div>
      <div class="ola">{saudacao}</div>
      <div class="total">{p ? fmtMoeda(p.atual.liquido) : '—'}</div>
      <div class="resumo">
        {#if p}{`Total líquido em ${p.atual.contas_liquido} ${p.atual.contas_liquido === 1 ? 'conta' : 'contas'}` + (varMes !== null ? ` · ${fmtPct(varMes)} no mês` : '')}{/if}
      </div>
    </div>
    <div class="acoes">
      <button class="btn claro" onclick={onregistrar}>Registrar saldos</button>
    </div>
  </div>
  <div class="numeros">
    <div><div class="rot">Não-líquido</div><div class="val">{p ? fmtMoeda(p.atual.nao_liquido) : '—'}</div></div>
    {#if p && p.atual.usd !== 0}
      <div>
        <div class="rot">Em dólar</div>
        <div class="val">{fmtMoeda(p.atual.usd, 'USD')}</div>
        {#if p.usd_em_brl !== null && p.cotacao_usd}<div class="mini">≈ {fmtMoeda(p.usd_em_brl)} · PTAX {fmtCotacao(p.cotacao_usd.valor_e4)}</div>{:else}<div class="mini">sem cotação disponível</div>{/if}
      </div>
    {/if}
  </div>
</section>

{#if erro}<div class="erro" role="alert">{erro}</div>{/if}

{#if p && (dias === null || dias >= DIAS_AVISO)}
  <div class="aviso">
    <span class="ponto"></span>
    {#if dias === null}
      <strong>Nenhum saldo registrado.</strong> Cadastre as contas e registre os saldos para ver o patrimônio.
    {:else}
      <strong>Saldos desatualizados.</strong> O último registro foi há {dias} dias.
    {/if}
    <button class="btn link" onclick={onregistrar}>Registrar agora</button>
  </div>
{/if}

{#if p}
  <div class="card">
    <div class="topo"><div class="k">Patrimônio · 12 meses</div><span class="legenda"><i class="l1"></i> Líquido <i class="l2"></i> Não-líquido</span></div>
    <Grafico rotulo="Patrimônio líquido e não-líquido no fim de cada mês, últimos 12 meses"
      rotulos={p.serie.map((s) => fmtMesCurto(s.mes))}
      series={[
        { nome: 'Líquido', cor: '#1a56b8', valores: p.serie.map((s) => s.liquido) },
        { nome: 'Não-líquido', cor: '#8fa3c4', tracejado: true, valores: p.serie.map((s) => s.nao_liquido) },
      ]} />
  </div>
{/if}

<style>
  .faixa { background: var(--marinho); color: #fff; border-radius: 4px; padding: 28px 32px; display: flex; flex-direction: column; gap: 24px; }
  .linha { display: flex; flex-wrap: wrap; gap: 12px; align-items: flex-start; justify-content: space-between; }
  .ola { font-size: 14px; color: var(--menu-texto-2); }
  .total { margin-top: 6px; font-size: 44px; font-weight: 300; letter-spacing: -.01em; }
  .resumo { font-size: 14px; color: var(--menu-texto); margin-top: 4px; }
  .acoes { display: flex; gap: 8px; flex-wrap: wrap; }
  .btn.claro { background: transparent; color: #fff; border-color: #5a77a8; }
  .btn.claro:hover { color: #fff; border-color: #fff; }
  .numeros { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 24px; border-top: 1px solid var(--marinho-linha); padding-top: 20px; }
  .rot { font-size: 13px; color: var(--menu-texto-2); }
  .val { font-size: 22px; margin-top: 4px; }
  .mini { font-size: 12px; color: #8fa3c4; }
  .aviso { display: flex; gap: 12px; align-items: center; background: #fff; border: 1px solid var(--borda); border-radius: 4px; padding: 12px 16px; font-size: 14px; flex-wrap: wrap; }
  .aviso strong { font-weight: 500; }
  .aviso .btn.link { margin-left: auto; font-size: 14px; }
  .ponto { width: 8px; height: 8px; border-radius: 50%; background: #c98a1b; }
  .topo { display: flex; justify-content: space-between; flex-wrap: wrap; gap: 8px; }
  .legenda { font-size: 12px; color: var(--texto-3); display: flex; align-items: center; gap: 6px; }
  .legenda i { display: inline-block; width: 16px; height: 0; border-top: 2px solid #1a56b8; }
  .legenda i.l2 { border-top: 2px dashed #8fa3c4; margin-left: 8px; }
</style>
