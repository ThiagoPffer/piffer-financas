<script lang="ts">
  import { onMount } from 'svelte'
  import { api, erroApi, type Planilha } from '../lib/api'
  import type { Conta } from '../lib/contas'
  import { fmtMoeda, fmtNum } from '../lib/dinheiro'
  import { fmtCompetencia } from '../lib/fluxo'
  import { nomeTipoConta, type Analise, type PropDescricao, type Resultado } from '../lib/importacao'

  let { onfluxo }: { onfluxo: (competencia: string) => void } = $props()

  const passos = ['Arquivo', 'Contas e cartões', 'Revisar', 'Importar']
  let passo = $state(0)
  let planilha = $state<Planilha | null>(null)
  let analise = $state<Analise | null>(null)
  let contas = $state<Conta[]>([])
  let importar = $state<Record<string, boolean>>({})
  let erro = $state('')
  let ocupado = $state(false)
  let substituir = $state(false)
  let resultado = $state<Resultado | null>(null)
  let verTodas = $state(false)
  let soAvulsos = $state(false)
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

  const linhas = $derived.by(() => {
    if (!analise) return []
    return analise.descricoes.filter((d) => !soAvulsos || d.tipo === 'avulso')
  })
  const visiveis = $derived(verTodas ? linhas : linhas.slice(0, LIMITE))
  const contadores = $derived.by(() => {
    if (!analise) return null
    return {
      ...analise.contadores,
      contas: analise.contas.filter((c) => importar[c.nome]).length,
      saldos: analise.contas.filter((c) => importar[c.nome]).length,
      recorrencias: analise.descricoes.filter((d) => d.tipo === 'recorrencia').length,
    }
  })

  function vira(d: PropDescricao): string {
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
      resultado = await api.req<Resultado>('POST', '/api/importacao', {
        arquivo: planilha.base64,
        data_saldos: analise.data_saldos,
        contas: analise.contas.map((c) => ({ nome: c.nome, tipo: c.tipo, moeda: c.moeda, importar: !!importar[c.nome] })),
        cartoes: analise.cartoes.map((c) => ({ nome: c.nome, dia_fechamento: Number(c.dia_fechamento), dia_vencimento: Number(c.dia_vencimento), conta_id: c.conta_id })),
        beneficio: analise.beneficio,
        descricoes: analise.descricoes
          .filter((d) => d.bloco === 'movimentacao' || d.bloco === 'beneficio')
          .map((d) => ({ chave: d.chave, tipo: d.tipo, conta_id: d.bloco === 'movimentacao' ? d.conta_id : null })),
        substituir,
      })
      passo = 3
    } catch (e) {
      erro = erroApi(e).message
    }
    ocupado = false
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
    <h1>Importar planilha</h1>
    <div class="nota">
      {#if analise && planilha}
        {`${planilha.nome} · abas ${analise.abas.join(', ')}. Nada é gravado até você confirmar.`}
      {:else}
        Lê a aba Saldos e as abas “Fluxo AAAA” do .xlsx exportado. Nada é gravado até você confirmar.
      {/if}
    </div>
  </div>
</div>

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
            <th scope="row">{c.nome}</th>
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
        <colgroup><col /><col style="width: 120px" /><col style="width: 120px" /><col style="width: 200px" /><col style="width: 90px" /></colgroup>
        <thead><tr><th scope="col">Cartão</th><th scope="col">Fechamento</th><th scope="col">Vencimento</th><th scope="col">Conta pagadora</th><th scope="col" class="num">Compras</th></tr></thead>
        <tbody>
          {#each analise.cartoes as k (k.nome)}
            <tr>
              <th scope="row">{k.nome}{#if k.cartao_id}<span class="sub">já cadastrado</span>{/if}</th>
              <td><input class="inp curto" type="number" min="1" max="31" aria-label={`Fechamento ${k.nome}`} bind:value={k.dia_fechamento} disabled={!!k.cartao_id} /></td>
              <td><input class="inp curto" type="number" min="1" max="31" aria-label={`Vencimento ${k.nome}`} bind:value={k.dia_vencimento} disabled={!!k.cartao_id} /></td>
              <td>
                <select class="inp" aria-label={`Conta pagadora ${k.nome}`} bind:value={k.conta_id} disabled={!!k.cartao_id}>
                  <option value={null}>Sem conta</option>
                  {#each pagadoras as c (c.id)}<option value={c.id}>{c.nome}</option>{/each}
                </select>
              </td>
              <td class="num">{k.compras}</td>
            </tr>
          {/each}
        </tbody>
      </table>
      <div class="nota">A fatura entra no mês do vencimento, como na planilha. Os dias servem para as compras novas.</div>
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
    <div class="topo"><div class="k">Como cada linha do fluxo vai entrar</div></div>
    <table class="t fixa">
      <colgroup><col /><col style="width: 220px" /><col style="width: 200px" /><col style="width: 130px" /></colgroup>
      <thead><tr><th scope="col">Linha da planilha</th><th scope="col">Vira</th><th scope="col">Conta / cartão</th><th scope="col" class="num">Último valor</th></tr></thead>
      <tbody>
        {#each visiveis as d (d.chave)}
          <tr>
            <th scope="row">{d.descricao}<span class="sub">{`${d.ocorrencias} ${d.ocorrencias === 1 ? 'mês' : 'meses'}${d.variavel ? ' · valor variável' : ''}`}</span></th>
            <td>
              {#if d.bloco === 'movimentacao' || d.bloco === 'beneficio'}
                <select class="inp" aria-label={`Como importar ${d.descricao}`} bind:value={d.tipo}>
                  <option value="recorrencia">Recorrência</option>
                  <option value="avulso">Lançamento avulso</option>
                </select>
              {:else}
                {vira(d)}
              {/if}
            </td>
            <td>
              {#if d.bloco === 'movimentacao'}
                <select class="inp" aria-label={`Conta de ${d.descricao}`} bind:value={d.conta_id}>
                  <option value={null}>Sem conta</option>
                  {#each lancaveis as c (c.id)}<option value={c.id}>{c.nome}</option>{/each}
                </select>
              {:else if d.bloco === 'beneficio'}
                {analise.beneficio.conta_id ? (beneficios.find((c) => c.id === analise!.beneficio.conta_id)?.nome ?? '') : analise.beneficio.nome}
              {:else}
                {d.cartao}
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
      · <button class="btn link" onclick={() => (soAvulsos = !soAvulsos)}>{soAvulsos ? 'Mostrar todas' : 'Só os lançamentos avulsos'}</button>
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
          <thead><tr><th scope="col">Mês</th><th scope="col" class="num">Planilha</th><th scope="col" class="num">Sistema</th><th scope="col"></th></tr></thead>
          <tbody>
            {#each resultado.divergencias as d (d.competencia)}
              <tr><th scope="row">{fmtCompetencia(d.competencia)}</th><td class="num">{fmtNum(d.planilha)}</td><td class="num">{fmtNum(d.sistema)}</td>
                <td><button class="btn link" onclick={() => onfluxo(d.competencia)}>Abrir</button></td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
    <div class="rodape">
      <button class="btn" onclick={recomecar}>Importar outra</button>
      <button class="btn primario" onclick={() => onfluxo(analise!.fim)}>Abrir fluxo</button>
    </div>
  </div>
{/if}

<style>
  .passos { list-style: none; display: flex; gap: 8px; padding: 0; margin: 0; flex-wrap: wrap; }
  .passos li { display: flex; align-items: center; gap: 8px; font-size: 14px; color: var(--texto-3); padding: 6px 14px 6px 6px; background: #fff; border: 1px solid var(--borda); border-radius: 2px; }
  .passos li.atual { color: var(--texto); border-color: var(--azul); font-weight: 500; }
  .passos li.feito { color: var(--texto-2); }
  .bola { width: 24px; height: 24px; border-radius: 50%; display: inline-flex; align-items: center; justify-content: center; font-size: 12px; background: #eef1f5; color: var(--texto-2); }
  .atual .bola { background: var(--azul); color: #fff; }
  .feito .bola { background: #e6f2ea; color: #1d6b3a; }
  .vazio-card { gap: 16px; }
  .vazio-card p { margin: 0; font-size: 14px; color: var(--texto-2); }
  .topo { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 8px; }
  .sem-pad { padding: 0; overflow: hidden; gap: 0; }
  .sem-pad .topo { padding: 14px 16px 10px; }
  .inp { height: 36px; border: 1px solid var(--borda-campo); border-radius: 2px; padding: 0 8px; font: inherit; font-size: 14px; background: #fff; max-width: 100%; box-sizing: border-box; }
  .inp.curto { width: 72px; }
  .campo-data { display: flex; align-items: center; gap: 8px; font-size: 13px; color: var(--texto-2); }
  .linha-form { display: flex; gap: 8px; flex-wrap: wrap; }
  .tag { font-size: 12px; color: var(--texto-2); background: #eef1f5; padding: 3px 8px; border-radius: 2px; }
  .tag.ok { color: #1d6b3a; background: #e6f2ea; }
  .sub { display: block; font-size: 12px; font-weight: 400; color: var(--texto-3); }
  .contadores { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 12px; }
  .grande { font-size: 26px; font-weight: 300; }
  .aviso { background: #fff8e8; border: 1px solid #ecd9a6; border-radius: 4px; padding: 12px 16px; font-size: 14px; display: flex; flex-direction: column; gap: 8px; }
  .aviso ul { margin: 0; padding-left: 18px; }
  .check { display: flex; align-items: center; gap: 8px; }
  .rodape { display: flex; justify-content: flex-end; gap: 8px; }
  .rodape-tabela { padding: 12px 16px; }
  .resumo { margin: 0; padding-left: 18px; font-size: 14px; line-height: 1.8; }
  .vazio { color: var(--texto-3); text-align: center; padding: 24px; }
</style>
