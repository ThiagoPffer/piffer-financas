<script lang="ts">
  import { onMount } from 'svelte'
  import { api, erroApi, type Planilha } from '../lib/api'
  import type { Conta } from '../lib/contas'
  import { fmtMoeda, fmtNum } from '../lib/dinheiro'
  import { fmtCompetencia } from '../lib/fluxo'
  import { aplicarRevisao, nomeTipoConta, type Analise, type EscDescricao, type PropDescricao, type Resultado, type Revisao } from '../lib/importacao'
  import HistoricoImportacoes from '../componentes/HistoricoImportacoes.svelte'
  import ResultadoImportacao from '../componentes/ResultadoImportacao.svelte'
  import RevisarRecorrencias from '../componentes/RevisarRecorrencias.svelte'

  let { onfluxo }: { onfluxo: (competencia: string) => void } = $props()

  const passos = ['Arquivo', 'Contas e cartões', 'Revisar', 'Importar']
  let passo = $state(0)
  let visao = $state<'nova' | 'historico'>('nova')
  let historicoID = $state<number | null>(null)
  let planilha = $state<Planilha | null>(null)
  let analise = $state<Analise | null>(null)
  let contas = $state<Conta[]>([])
  let importar = $state<Record<string, boolean>>({})
  let erro = $state('')
  let ocupado = $state(false)
  let substituir = $state(false)
  let resultado = $state<Resultado | null>(null)
  // Último pedido enviado (reaproveitado na revisão das recorrências).
  let pedido = $state<{ descricoes: EscDescricao[]; [k: string]: unknown } | null>(null)
  let revisando = $state(false)
  let msgRevisao = $state('')
  let verTodas = $state(false)
  let filtro = $state<'todas' | 'recorrencia' | 'avulso' | 'cartao' | 'ignorar'>('todas')
  // Conta escolhida por cartão/descrição: "id:N" (já cadastrada), "nome:X" (criada nesta importação) ou "".
  let contaCartao = $state<Record<string, string>>({})
  let contaDesc = $state<Record<string, string>>({})
  let nomeCartao = $state<Record<string, string>>({})
  let usarCartao = $state<Record<string, boolean>>({})
  const LIMITE = 8

  onMount(async () => {
    try {
      contas = (await api.req<{ contas: Conta[] }>('GET', '/api/contas')).contas
    } catch (e) {
      erro = erroApi(e).message
    }
  })

  async function escolher() {
    erro = ''
    try {
      const p = await api.escolherPlanilha()
      if (!p.nome) return
      ocupado = true
      planilha = p
      analise = await api.req<Analise>('POST', '/api/importacao/analise', { arquivo: p.base64 })
      importar = Object.fromEntries(analise.contas.map((c) => [c.nome, true]))
      contaCartao = Object.fromEntries(analise.cartoes.map((c) => [c.nome, c.conta_id ? `id:${c.conta_id}` : '']))
      nomeCartao = Object.fromEntries(analise.cartoes.map((c) => [c.nome, c.nome]))
      usarCartao = Object.fromEntries(analise.cartoes.map((c) => [c.nome, true]))
      contaDesc = Object.fromEntries(analise.descricoes.map((d) => [d.chave, d.conta_id ? `id:${d.conta_id}` : '']))
      filtro = 'todas'
      verTodas = false
      substituir = false
      passo = 1
    } catch (e) {
      erro = erroApi(e).message
    }
    ocupado = false
  }

  const beneficios = $derived(contas.filter((c) => c.tipo === 'beneficio' && !c.arquivada_em))
  const pagadoras = $derived(contas.filter((c) => c.tipo !== 'beneficio' && c.moeda === 'BRL' && !c.arquivada_em))
  const lancaveis = $derived(contas.filter((c) => !c.arquivada_em))
  // Contas da aba Saldos que serão criadas agora: já podem ser escolhidas como conta.
  const novas = $derived(analise ? analise.contas.filter((c) => !c.conta_id && importar[c.nome]) : [])
  const novasPagadoras = $derived(novas.filter((c) => c.tipo !== 'beneficio' && c.moeda === 'BRL'))
  const ignorados = $derived(new Set(analise ? analise.cartoes.filter((c) => !usarCartao[c.nome]).map((c) => c.nome) : []))

  function cartaoIgnorado(d: PropDescricao): boolean {
    return (d.bloco === 'cartao' || d.bloco === 'fatura') && !!d.cartao && ignorados.has(d.cartao)
  }

  function conta(v: string): { conta_id: number | null; conta_nome: string } {
    if (v.startsWith('id:')) return { conta_id: Number(v.slice(3)), conta_nome: '' }
    if (v.startsWith('nome:')) return { conta_id: null, conta_nome: v.slice(5) }
    return { conta_id: null, conta_nome: '' }
  }

  const linhas = $derived.by(() => {
    if (!analise) return []
    return analise.descricoes.filter((d) => {
      switch (filtro) {
        case 'recorrencia': return d.tipo === 'recorrencia'
        case 'avulso': return d.tipo === 'avulso'
        case 'cartao': return d.bloco === 'cartao' || d.bloco === 'fatura'
        case 'ignorar': return d.tipo === 'ignorar' || cartaoIgnorado(d)
        default: return true
      }
    })
  })
  const visiveis = $derived(verTodas ? linhas : linhas.slice(0, LIMITE))
  const contadores = $derived.by(() => {
    if (!analise) return null
    const ign = analise.cartoes.filter((c) => ignorados.has(c.nome)).reduce((s, c) => s + c.compras, 0)
    const fora = analise.descricoes.filter((d) => d.tipo === 'ignorar').reduce((s, d) => s + d.ocorrencias, 0)
    return {
      ...analise.contadores,
      contas: analise.contas.filter((c) => importar[c.nome]).length,
      saldos: analise.contas.filter((c) => importar[c.nome]).reduce((n, c) => n + 1 + (c.historico ?? 0), 0),
      lancamentos: analise.contadores.lancamentos - fora,
      compras: analise.contadores.compras - ign,
      recorrencias: analise.descricoes.filter((d) => d.tipo === 'recorrencia').length,
    }
  })

  function vira(d: PropDescricao): string {
    if (cartaoIgnorado(d)) return d.tipo === 'fatura' ? 'Lançamento avulso' : 'Não entra'
    switch (d.tipo) {
      case 'fatura': return 'Fatura de cartão'
      case 'parcela': return `Parcelada em ${d.parcelas}x`
      case 'compra': return 'Compra à vista'
      default: return ''
    }
  }

  async function confirmar() {
    if (!analise || !planilha) return
    erro = ''
    ocupado = true
    try {
      pedido = {
        arquivo: planilha.base64,
        nome_arquivo: planilha.nome,
        data_saldos: analise.data_saldos,
        contas: analise.contas.map((c) => ({ nome: c.nome, tipo: c.tipo, moeda: c.moeda, importar: !!importar[c.nome] })),
        cartoes: analise.cartoes.map((c) => ({
          nome: c.nome,
          novo_nome: (nomeCartao[c.nome] ?? '').trim() !== c.nome ? (nomeCartao[c.nome] ?? '').trim() : '',
          ignorar: !usarCartao[c.nome],
          dia_fechamento: Number(c.dia_fechamento),
          dia_vencimento: Number(c.dia_vencimento),
          ...conta(contaCartao[c.nome] ?? ''),
        })),
        beneficio: analise.beneficio,
        descricoes: analise.descricoes
          .filter((d) => d.bloco === 'movimentacao' || d.bloco === 'beneficio')
          .map((d) => ({ chave: d.chave, tipo: d.tipo, ...(d.bloco === 'movimentacao' ? conta(contaDesc[d.chave] ?? '') : { conta_id: null, conta_nome: '' }) })),
        substituir,
      }
      resultado = await api.req<Resultado>('POST', '/api/importacao', pedido)
      msgRevisao = ''
      passo = 3
    } catch (e) {
      erro = erroApi(e).message
    }
    ocupado = false
  }

  // Revisão das recorrências: reaplica a mesma importação com as escolhas revistas
  // (substitui só o que veio dela; as escolhas valem também para a sincronização).
  async function aplicarRevisaoRec(rev: Record<string, Revisao>) {
    if (!pedido || !resultado?.recorrencias_criadas) return
    const r = aplicarRevisao(pedido.descricoes, resultado.recorrencias_criadas, rev)
    if (!r.mudou) return
    erro = ''
    revisando = true
    try {
      const novo = { ...pedido, descricoes: r.descricoes, substituir: true }
      const res = await api.req<Resultado>('POST', '/api/importacao', novo)
      const antes = resultado.recorrencias_criadas.length
      pedido = novo
      resultado = res
      msgRevisao = `Revisão aplicada: ${res.recorrencias_criadas?.length ?? 0} recorrências mantidas de ${antes}.`
    } catch (e) {
      erro = erroApi(e).message
    }
    revisando = false
  }

  function recomecar() {
    passo = 0
    planilha = null
    analise = null
    resultado = null
    erro = ''
  }
</script>

<div class="cabecalho">
  <div>
    <div class="titulo">
      <h1>Importar planilha</h1>
      <div class="seg" role="group" aria-label="Visão">
        <button aria-pressed={visao === 'nova'} onclick={() => (visao = 'nova')}>Nova importação</button>
        <button aria-pressed={visao === 'historico'} onclick={() => { historicoID = null; visao = 'historico' }}>Histórico</button>
      </div>
    </div>
    <div class="nota">
      {#if visao === 'historico'}
        Importações feitas por aqui e pela sincronização com o Google Sheets, com as divergências de cada uma.
      {:else if analise && planilha}
        {`${planilha.nome} · abas ${analise.abas.join(', ')}. Nada é gravado até você confirmar.`}
      {:else}
        Lê a aba Saldos e as abas “Fluxo AAAA” do .xlsx exportado. Nada é gravado até você confirmar.
      {/if}
    </div>
  </div>
</div>

{#if visao === 'historico'}
  <HistoricoImportacoes {onfluxo} inicial={historicoID} />
{:else}
<ol class="passos" aria-label="Etapas">
  {#each passos as nome, i}
    <li class:feito={i < passo || (i === 3 && resultado)} class:atual={i === passo && !(i === 3 && resultado)} aria-current={i === passo ? 'step' : undefined}>
      <span class="bola">{i < passo || (i === 3 && resultado) ? '✓' : i + 1}</span>{nome}
    </li>
  {/each}
</ol>

{#if erro}<div class="erro" role="alert">{erro}</div>{/if}

{#if passo === 0}
  <div class="card vazio-card">
    <p>Escolha o arquivo .xlsx com a aba <strong>Saldos</strong> e as abas <strong>Fluxo 2023</strong>, <strong>Fluxo 2024</strong> e assim por diante.</p>
    <div><button class="btn primario" onclick={escolher} disabled={ocupado}>{ocupado ? 'Lendo a planilha…' : 'Escolher planilha .xlsx'}</button></div>
  </div>
{:else if analise && passo === 1}
  <div class="card">
    <div class="topo"><div class="k">Contas da aba Saldos</div>
      <label class="campo-data">Data dos saldos <input class="inp" type="date" bind:value={analise.data_saldos} /></label>
    </div>
    <table class="t fixa">
      <colgroup><col style="width: 70px" /><col /><col style="width: 170px" /><col style="width: 90px" /><col style="width: 150px" /><col style="width: 130px" /></colgroup>
      <thead><tr><th scope="col">Importar</th><th scope="col">Conta</th><th scope="col">Tipo</th><th scope="col">Moeda</th><th scope="col" class="num">Saldo</th><th scope="col">Cadastro</th></tr></thead>
      <tbody>
        {#each analise.contas as c (c.nome)}
          <tr>
            <td><input type="checkbox" aria-label={`Importar ${c.nome}`} bind:checked={importar[c.nome]} /></td>
            <th scope="row">{c.nome}{#if c.historico}<span class="sub">{`+ ${c.historico} ${c.historico === 1 ? 'registro antigo' : 'registros antigos'}`}</span>{/if}</th>
            <td>
              {#if c.conta_id}<span class="nota">{nomeTipoConta[c.tipo]}</span>{:else}
                <select class="inp" aria-label={`Tipo de ${c.nome}`} bind:value={c.tipo}>
                  {#each Object.entries(nomeTipoConta) as [v, n]}<option value={v}>{n}</option>{/each}
                </select>
              {/if}
            </td>
            <td>{c.moeda}</td>
            <td class="num">{fmtMoeda(c.saldo, c.moeda)}</td>
            <td><span class="tag" class:ok={!c.conta_id}>{c.conta_id ? 'já cadastrada' : 'nova'}</span></td>
          </tr>
        {:else}
          <tr><td colspan="6" class="vazio">A planilha não tem aba Saldos.</td></tr>
        {/each}
      </tbody>
    </table>
    <div class="nota">Contas já cadastradas (mesmo nome) recebem o saldo na data escolhida; o tipo delas não muda.</div>
  </div>

  {#if analise.beneficio.usado}
    <div class="card">
      <div class="k">Conta do bloco VA/VR</div>
      <div class="linha-form">
        <select class="inp" aria-label="Conta de benefício" bind:value={analise.beneficio.conta_id}>
          <option value={null}>Criar conta nova</option>
          {#each beneficios as c (c.id)}<option value={c.id}>{c.nome}</option>{/each}
        </select>
        {#if analise.beneficio.conta_id === null}<input class="inp" aria-label="Nome da conta nova" bind:value={analise.beneficio.nome} />{/if}
      </div>
    </div>
  {/if}

  {#if analise.cartoes.length}
    <div class="card">
      <div class="k">Cartões encontrados nos detalhamentos de fatura</div>
      <table class="t fixa">
        <colgroup><col style="width: 70px" /><col /><col style="width: 110px" /><col style="width: 110px" /><col style="width: 200px" /><col style="width: 80px" /></colgroup>
        <thead><tr><th scope="col">Importar</th><th scope="col">Cartão</th><th scope="col">Fechamento</th><th scope="col">Vencimento</th><th scope="col">Conta pagadora</th><th scope="col" class="num">Compras</th></tr></thead>
        <tbody>
          {#each analise.cartoes as k (k.nome)}
            {@const fora = !usarCartao[k.nome]}
            <tr class:desligado={fora}>
              <td><input type="checkbox" aria-label={`Importar cartão ${k.nome}`} bind:checked={usarCartao[k.nome]} /></td>
              <th scope="row">
                {#if k.cartao_id}{k.nome}<span class="sub">já cadastrado</span>
                {:else}<input class="inp nome" aria-label={`Nome do cartão ${k.nome}`} bind:value={nomeCartao[k.nome]} disabled={fora} />
                  {#if (nomeCartao[k.nome] ?? '').trim() !== k.nome}<span class="sub">{`na planilha: ${k.nome}`}</span>{/if}
                {/if}
              </th>
              <td><input class="inp curto" type="number" min="1" max="31" aria-label={`Fechamento ${k.nome}`} bind:value={k.dia_fechamento} disabled={!!k.cartao_id || fora} /></td>
              <td><input class="inp curto" type="number" min="1" max="31" aria-label={`Vencimento ${k.nome}`} bind:value={k.dia_vencimento} disabled={!!k.cartao_id || fora} /></td>
              <td>
                <select class="inp" aria-label={`Conta pagadora ${k.nome}`} bind:value={contaCartao[k.nome]} disabled={!!k.cartao_id || fora}>
                  <option value="">Sem conta</option>
                  {#if novasPagadoras.length}<optgroup label="Contas desta importação">{#each novasPagadoras as c (c.nome)}<option value={`nome:${c.nome}`}>{c.nome}</option>{/each}</optgroup>{/if}
                  {#if pagadoras.length}<optgroup label="Já cadastradas">{#each pagadoras as c (c.id)}<option value={`id:${c.id}`}>{c.nome}</option>{/each}</optgroup>{/if}
                </select>
              </td>
              <td class="num">{k.compras}</td>
            </tr>
          {/each}
        </tbody>
      </table>
      <div class="nota">A fatura entra no mês do vencimento, como na planilha. Os dias servem para as compras novas. Cartão desmarcado não é criado e as compras dele não entram; nos meses antigos, a linha da fatura vira lançamento comum, para o TOTAL não mudar.</div>
    </div>
  {/if}
  <div class="rodape">
    <button class="btn" onclick={recomecar}>Voltar</button>
    <button class="btn primario" onclick={() => (passo = 2)}>Continuar</button>
  </div>
{:else if analise && contadores && passo === 2}
  <div class="contadores">
    <div class="card"><div class="k">Contas</div><div class="grande">{contadores.contas}</div></div>
    <div class="card"><div class="k">Registros de saldo</div><div class="grande">{contadores.saldos}</div></div>
    <div class="card"><div class="k">Lançamentos</div><div class="grande">{contadores.lancamentos}</div></div>
    <div class="card"><div class="k">Compras no cartão</div><div class="grande">{contadores.compras}</div></div>
    <div class="card"><div class="k">Recorrências</div><div class="grande">{contadores.recorrencias}</div></div>
  </div>
  <div class="nota">{`Período: ${fmtCompetencia(analise.inicio)} a ${fmtCompetencia(analise.fim)}. A planilha não tem o dia de cada linha: lançamentos e recorrências entram no dia 1.`}</div>

  {#if analise.avisos.length}
    <div class="aviso" role="status">
      <strong>Pontos de atenção na planilha</strong>
      <ul>{#each analise.avisos as a}<li>{a}</li>{/each}</ul>
    </div>
  {/if}

  <div class="card sem-pad">
    <div class="topo"><div class="k">Como cada linha do fluxo vai entrar</div>
      <div class="filtros" role="group" aria-label="Filtrar linhas">
        {#each [['todas', 'Todas'], ['recorrencia', 'Recorrências'], ['avulso', 'Avulsos'], ['cartao', 'Cartão'], ['ignorar', 'Não importadas']] as [v, n]}
          <button class="chip" class:ativo={filtro === v} aria-pressed={filtro === v} onclick={() => { filtro = v as typeof filtro; verTodas = false }}>{n}</button>
        {/each}
      </div>
    </div>
    <table class="t fixa">
      <colgroup><col /><col style="width: 220px" /><col style="width: 200px" /><col style="width: 130px" /></colgroup>
      <thead><tr><th scope="col">Linha da planilha</th><th scope="col">Vira</th><th scope="col">Conta / cartão</th><th scope="col" class="num">Último valor</th></tr></thead>
      <tbody>
        {#each visiveis as d (d.chave)}
          <tr class:desligado={d.tipo === 'ignorar' || (cartaoIgnorado(d) && d.tipo !== 'fatura')}>
            <th scope="row">{d.descricao}<span class="sub">{`${d.ocorrencias} ${d.ocorrencias === 1 ? 'mês' : 'meses'}${d.variavel ? ' · valor variável' : ''}`}</span></th>
            <td>
              {#if d.bloco === 'movimentacao' || d.bloco === 'beneficio'}
                <select class="inp" aria-label={`Como importar ${d.descricao}`} bind:value={d.tipo}>
                  <option value="recorrencia">Recorrência</option>
                  <option value="avulso">Lançamento avulso</option>
                  <option value="ignorar">Não importar</option>
                </select>
              {:else}
                {vira(d)}
              {/if}
            </td>
            <td>
              {#if d.bloco === 'movimentacao'}
                <select class="inp" aria-label={`Conta de ${d.descricao}`} bind:value={contaDesc[d.chave]} disabled={d.tipo === 'ignorar'}>
                  <option value="">Sem conta</option>
                  {#if novas.length}<optgroup label="Contas desta importação">{#each novas as c (c.nome)}<option value={`nome:${c.nome}`}>{c.nome}</option>{/each}</optgroup>{/if}
                  {#if lancaveis.length}<optgroup label="Já cadastradas">{#each lancaveis as c (c.id)}<option value={`id:${c.id}`}>{c.nome}</option>{/each}</optgroup>{/if}
                </select>
              {:else if d.bloco === 'beneficio'}
                {analise.beneficio.conta_id ? (beneficios.find((c) => c.id === analise!.beneficio.conta_id)?.nome ?? '') : analise.beneficio.nome}
              {:else}
                {d.cartao ? (nomeCartao[d.cartao] ?? d.cartao) : ''}
              {/if}
            </td>
            <td class="num" class:neg={d.ultimo_valor < 0}>{d.ultimo_valor ? fmtNum(d.ultimo_valor) : '—'}</td>
          </tr>
        {/each}
      </tbody>
    </table>
    <div class="rodape-tabela nota">
      {`Mostrando ${visiveis.length} de ${linhas.length} descrições distintas`}
      {#if linhas.length > LIMITE} · <button class="btn link" onclick={() => (verTodas = !verTodas)}>{verTodas ? 'Mostrar menos' : 'Ver todas'}</button>{/if}
    </div>
  </div>

  {#if analise.ja_importado}
    <div class="aviso" role="status">
      <strong>Já existe uma importação.</strong> Para importar de novo, os lançamentos, compras e recorrências importados antes serão apagados (contas, cartões e o que você lançou à mão ficam).
      <label class="check"><input type="checkbox" bind:checked={substituir} /> Substituir a importação anterior</label>
    </div>
  {/if}

  <div class="rodape">
    <button class="btn" onclick={() => (passo = 1)}>Voltar</button>
    <button class="btn primario" onclick={confirmar} disabled={ocupado || (analise.ja_importado && !substituir)}>{ocupado ? 'Importando…' : 'Importar'}</button>
  </div>
{:else if resultado && analise}
  <div class="card">
    <div class="k">Importação concluída</div>
    <ResultadoImportacao {resultado} {onfluxo} />
    {#if msgRevisao}<div class="sucesso" role="status">{msgRevisao}</div>{/if}
    {#if erro}<div class="erro" role="status">{erro}</div>{/if}
    {#if resultado.recorrencias_criadas?.length}
      <RevisarRecorrencias criadas={resultado.recorrencias_criadas} ocupado={revisando} onaplicar={aplicarRevisaoRec} />
    {/if}
    <div class="rodape">
      {#if resultado.historico_id}<button class="btn" onclick={() => { historicoID = resultado!.historico_id ?? null; visao = 'historico' }}>Ver no histórico</button>{/if}
      <button class="btn" onclick={recomecar}>Importar outra</button>
      <button class="btn primario" onclick={() => onfluxo(analise!.fim)}>Abrir fluxo</button>
    </div>
  </div>
{/if}
{/if}

<style>
  .titulo { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; }
  .passos { list-style: none; display: flex; gap: 8px; padding: 0; margin: 0; flex-wrap: wrap; }
  .passos li { display: flex; align-items: center; gap: 8px; font-size: 14px; color: var(--texto-3); padding: 6px 14px 6px 6px; background: var(--superficie); border: 1px solid var(--borda); border-radius: 2px; }
  .passos li.atual { color: var(--texto); border-color: var(--azul); font-weight: 500; }
  .passos li.feito { color: var(--texto-2); }
  .bola { width: 24px; height: 24px; border-radius: 50%; display: inline-flex; align-items: center; justify-content: center; font-size: 12px; background: var(--realce); color: var(--texto-2); }
  .atual .bola { background: var(--azul); color: #fff; }
  .feito .bola { background: var(--ok-fundo); color: var(--ok-texto); }
  .vazio-card { gap: 16px; }
  .vazio-card p { margin: 0; font-size: 14px; color: var(--texto-2); }
  .topo { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 8px; }
  .sem-pad { padding: 0; overflow: hidden; gap: 0; }
  .sem-pad .topo { padding: 14px 16px 10px; }
  .inp { height: 36px; border: 1px solid var(--borda-campo); border-radius: 2px; padding: 0 8px; font: inherit; font-size: 14px; background: var(--superficie); max-width: 100%; box-sizing: border-box; }
  .inp.curto { width: 72px; }
  .inp.nome { width: 100%; }
  tr.desligado th, tr.desligado td { color: var(--texto-3); }
  tr.desligado th { text-decoration: line-through; }
  tr.desligado th .inp, tr.desligado th .sub { text-decoration: none; }
  .filtros { display: flex; gap: 6px; flex-wrap: wrap; }
  .chip { font: inherit; font-size: 13px; height: 28px; padding: 0 12px; border: 1px solid var(--borda); border-radius: 14px; background: var(--superficie); color: var(--texto-2); cursor: pointer; }
  .chip:hover { border-color: var(--azul); color: var(--texto); }
  .chip.ativo { background: var(--azul); border-color: var(--azul); color: #fff; }
  .campo-data { display: flex; align-items: center; gap: 8px; font-size: 13px; color: var(--texto-2); }
  .linha-form { display: flex; gap: 8px; flex-wrap: wrap; }
  .tag { font-size: 12px; color: var(--texto-2); background: var(--realce); padding: 3px 8px; border-radius: 2px; }
  .tag.ok { color: var(--ok-texto); background: var(--ok-fundo); }
  .sub { display: block; font-size: 12px; font-weight: 400; color: var(--texto-3); }
  .contadores { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 12px; }
  .grande { font-size: 26px; font-weight: 300; }
  .aviso { background: var(--aviso-fundo); border: 1px solid var(--aviso-borda); border-radius: 4px; padding: 12px 16px; font-size: 14px; display: flex; flex-direction: column; gap: 8px; }
  .aviso ul { margin: 0; padding-left: 18px; }
  .check { display: flex; align-items: center; gap: 8px; }
  .rodape { display: flex; justify-content: flex-end; gap: 8px; }
  .rodape-tabela { padding: 12px 16px; }
  .vazio { color: var(--texto-3); text-align: center; padding: 24px; }
</style>
