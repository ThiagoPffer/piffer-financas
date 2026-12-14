<script lang="ts">
  import Grafico from '../componentes/Grafico.svelte'
  import { api, erroApi } from '../lib/api'
  import type { Patrimonio } from '../lib/contas'
  import type { Lancamento, Mes } from '../lib/fluxo'
  import { diaMesISO, dd, type ResumoFatura } from '../lib/cartoes'
  import type { Tela } from '../lib/telas'
  import { fmtMoeda, fmtPct, fmtCotacao } from '../lib/dinheiro'
  import { diasDesde, fmtDiaMes, fmtMesCurto, nomeMes } from '../lib/formato'

  let { login, onregistrar, onlancar, onabrir, recarregar = 0 }: {
    login: string
    onregistrar: () => void
    onlancar: () => void
    onabrir: (t: Tela) => void
    recarregar?: number
  } = $props()

  /** A partir de quantos dias sem registro o aviso aparece. */
  const DIAS_AVISO = 7

  let p = $state<Patrimonio | null>(null)
  let fluxo = $state<Mes | null>(null)
  let faturas = $state<ResumoFatura[]>([])
  let proximas = $state<Lancamento[]>([])
  let erro = $state('')
  const hoje = new Date()

  $effect(() => {
    recarregar
    api.req<Patrimonio>('GET', '/api/patrimonio')
      .then((r) => { p = r; erro = '' })
      .catch((e) => (erro = erroApi(e).message))
    api.req<Mes>('GET', `/api/fluxo/${hoje.getFullYear()}/${hoje.getMonth() + 1}`)
      .then((r) => (fluxo = r))
      .catch((e) => (erro = erroApi(e).message))
    api.req<{ faturas: ResumoFatura[] }>('GET', `/api/faturas/${hoje.getFullYear()}-${dd(hoje.getMonth() + 1)}`)
      .then((r) => (faturas = r.faturas))
      .catch((e) => (erro = erroApi(e).message))
    api.req<{ lancamentos: Lancamento[] }>('GET', '/api/recorrencias/proximas?limite=4')
      .then((r) => (proximas = r.lancamentos))
      .catch((e) => (erro = erroApi(e).message))
  })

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
      <button class="btn primario" onclick={onlancar}>+ Novo lançamento</button>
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
    <div><div class="rot">Resultado do mês</div><div class="val">{fluxo ? fmtMoeda(fluxo.resumo.total) : '—'}</div></div>
    <div><div class="rot">Acumulado no ano</div><div class="val">{fluxo ? fmtMoeda(fluxo.resumo.acumulado_ano) : '—'}</div></div>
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
  <div class="linha-cards">
  <div class="col-principal">
  <div class="card">
    <div class="topo"><div class="k">Patrimônio · 12 meses</div><span class="legenda"><i class="l1"></i> Líquido <i class="l2"></i> Não-líquido</span></div>
    <Grafico rotulo="Patrimônio líquido e não-líquido no fim de cada mês, últimos 12 meses"
      rotulos={p.serie.map((s) => fmtMesCurto(s.mes))}
      series={[
        { nome: 'Líquido', cor: '#1a56b8', valores: p.serie.map((s) => s.liquido) },
        { nome: 'Não-líquido', cor: '#8fa3c4', tracejado: true, valores: p.serie.map((s) => s.nao_liquido) },
      ]} />
  </div>
  {#if proximas.length}
    <div class="card">
      <div class="topo"><div class="k">Próximas recorrências</div><button class="btn link" onclick={() => onabrir('recorrencias')}>Gerenciar</button></div>
      {#each proximas as l (l.id)}
        <div class="row"><span>{`${fmtDiaMes(l.data)} · ${l.descricao}`}</span><strong>{fmtMoeda(l.valor)}</strong></div>
      {/each}
    </div>
  {/if}
  </div>
  {#if fluxo}
    <div class="card lateral">
      <div class="topo"><div class="k">Fluxo de {nomeMes(hoje.getMonth())}</div><button class="btn link" onclick={() => onabrir('fluxo')}>Abrir fluxo</button></div>
      <div class="row"><span>Entradas</span><strong>{fmtMoeda(fluxo.resumo.entradas)}</strong></div>
      <div class="row"><span>Saídas</span><strong>{fmtMoeda(fluxo.resumo.saidas)}</strong></div>
      <div class="row total"><span>TOTAL</span><strong>{fmtMoeda(fluxo.resumo.total)}</strong></div>
      {#if fluxo.beneficio.lancamentos.length || fluxo.beneficio.saldo}
        <div class="k sub">VA/VR</div>
        <div class="row"><span>Gastos no mês</span><strong>{fmtMoeda(fluxo.beneficio.gastos)}</strong></div>
        <div class="row total"><span>Saldo</span><strong>{fmtMoeda(fluxo.beneficio.saldo)}</strong></div>
      {/if}
    </div>
  {/if}
  {#if faturas.length}
    <div class="card lateral">
      <div class="topo"><div class="k">Faturas de {nomeMes(hoje.getMonth())}</div><button class="btn link" onclick={() => onabrir('cartoes')}>Ver cartões</button></div>
      {#each faturas as f (f.cartao.id)}
        <div class="row">
          <span>{f.cartao.nome} <span class="mini2">{`vence ${diaMesISO(f.fatura.vencimento)} · ${f.situacao}`}</span></span>
          <strong>{fmtMoeda(f.total)}</strong>
        </div>
      {/each}
      <div class="row total"><span>Total</span><strong>{fmtMoeda(faturas.reduce((a, f) => a + f.total, 0))}</strong></div>
    </div>
  {/if}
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
  .aviso { display: flex; gap: 12px; align-items: center; background: var(--superficie); border: 1px solid var(--borda); border-radius: 4px; padding: 12px 16px; font-size: 14px; flex-wrap: wrap; }
  .aviso strong { font-weight: 500; }
  .aviso .btn.link { margin-left: auto; font-size: 14px; }
  .ponto { width: 8px; height: 8px; border-radius: 50%; background: #c98a1b; }
  .linha-cards { display: flex; flex-wrap: wrap; gap: 12px; align-items: flex-start; }
  .col-principal { flex: 2 1 420px; display: flex; flex-direction: column; gap: 12px; min-width: 0; }
  .lateral { flex: 1 1 260px; }
  .row { display: flex; justify-content: space-between; gap: 12px; font-size: 14px; padding: 8px 0; border-bottom: 1px solid var(--linha); }
  .row strong { font-weight: 500; }
  .row.total { border-bottom: 0; font-weight: 600; }
  .k.sub { margin-top: 8px; }
  .mini2 { display: block; font-size: 12px; color: var(--texto-3); }
  .topo { display: flex; justify-content: space-between; flex-wrap: wrap; gap: 8px; }
  .legenda { font-size: 12px; color: var(--texto-3); display: flex; align-items: center; gap: 6px; }
  .legenda i { display: inline-block; width: 16px; height: 0; border-top: 2px solid #1a56b8; }
  .legenda i.l2 { border-top: 2px dashed #8fa3c4; margin-left: 8px; }
</style>
