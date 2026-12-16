<script lang="ts">
  import { onMount } from 'svelte'
  import { api, erroApi, type Me, type Status } from '../lib/api'
  import { fmtDataHora, fmtMesAno, fmtDigital, fmtData } from '../lib/formato'
  import { fmtCotacao } from '../lib/dinheiro'
  import type { Cotacao } from '../lib/contas'
  import { salvarTema, temaSalvo, type Tema } from '../lib/tema'
  import SincronizacaoSheets from '../componentes/SincronizacaoSheets.svelte'
  import Dispositivos from '../componentes/Dispositivos.svelte'
  import { avisoCertificado } from '../lib/dispositivos'

  let { me, onsair }: { me: Me | null; onsair: () => void } = $props()

  let status = $state<Status | null>(null)
  interface Externo { quando: string; ok: boolean; arquivo?: string; destino?: string; erro?: string; ultimo_ok?: string; atrasado: boolean }
  interface Backup { ativo: boolean; ultimo: { inicio: string; ok: boolean; bytes: number; erro?: string } | null; arquivos: string[]; externo: Externo | null }
  let backup = $state<Backup | null>(null)
  let msgBackup = $state<{ ok: boolean; texto: string } | null>(null)
  let carregando = $state(true)
  let tema = $state<Tema>(temaSalvo())
  function escolherTema(t: Tema) {
    tema = t
    salvarTema(t)
  }

  // Servidor e dispositivo
  let editandoServidor = $state(false)
  let url = $state('')
  let dispositivo = $state('')
  let msgServidor = $state<{ ok: boolean; texto: string } | null>(null)

  // Certificado
  let caminhoCert = $state('')
  let senhaCert = $state('')
  let msgCert = $state<{ ok: boolean; texto: string } | null>(null)

  // Senha
  let trocandoSenha = $state(false)
  let senhaAtual = $state('')
  let senhaNova = $state('')
  let senhaConf = $state('')
  let msgSenha = $state<{ ok: boolean; texto: string } | null>(null)

  let cotacao = $state<Cotacao | null>(null)
  let erroCotacao = $state('')

  async function carregarCotacao() {
    if (!me) return
    try {
      cotacao = await api.req<Cotacao>('GET', '/api/cotacoes/usd')
      erroCotacao = ''
    } catch (e) {
      erroCotacao = erroApi(e).message
    }
  }

  async function carregarBackup() {
    if (!me) return
    try {
      backup = await api.req<Backup>('GET', '/api/backup')
    } catch (e) {
      msgBackup = { ok: false, texto: erroApi(e).message }
    }
  }

  async function baixarBackup() {
    msgBackup = null
    try {
      const p = await api.baixarBackup()
      if (p) msgBackup = { ok: true, texto: `Cópia salva em ${p}` }
    } catch (e) {
      msgBackup = { ok: false, texto: erroApi(e).message }
    }
  }

  const situacaoBackup = $derived.by(() => {
    if (!backup) return '—'
    if (!backup.ativo) return 'desativado no servidor'
    if (!backup.ultimo) return 'ainda não rodou'
    return `${fmtDataHora(backup.ultimo.inicio)} · ${backup.ultimo.ok ? 'ok' : 'falhou'}`
  })

  const situacaoExterno = $derived.by(() => {
    const e = backup?.externo
    if (!e) return 'não configurado'
    if (e.ok && !e.atrasado) return `${fmtDataHora(e.quando)} · conferido`
    if (e.ok) return `${fmtDataHora(e.quando)} · atrasado`
    return `${fmtDataHora(e.quando)} · falhou`
  })
  const alertaExterno = $derived.by(() => {
    const e = backup?.externo
    if (!e || (e.ok && !e.atrasado)) return ''
    const ult = e.ultimo_ok ? `Última cópia conferida: ${fmtDataHora(e.ultimo_ok)}.` : 'Nenhuma cópia externa conferida ainda.'
    return `${e.erro ? e.erro + '. ' : ''}${e.atrasado ? 'Sem cópia externa há mais de 36 h. ' : ''}${ult}`
  })

  async function carregar() {
    carregarCotacao()
    carregarBackup()
    carregando = true
    try {
      status = await api.status()
      url = status.api_url
      dispositivo = status.dispositivo
      if (!status.api_url) editandoServidor = true
    } catch (e) {
      msgServidor = { ok: false, texto: erroApi(e).message }
    }
    carregando = false
  }

  async function salvarServidor(e: SubmitEvent) {
    e.preventDefault()
    msgServidor = null
    try {
      await api.salvarServidor(url, dispositivo)
      editandoServidor = false
      await carregar()
      msgServidor = status?.servidor.ok ? { ok: true, texto: 'Servidor salvo e conectado.' } : { ok: false, texto: 'Salvo, mas o servidor não respondeu: ' + (status?.servidor.erro ?? '') }
    } catch (ex) {
      msgServidor = { ok: false, texto: erroApi(ex).message }
    }
  }

  async function escolherCert() {
    msgCert = null
    try {
      caminhoCert = await api.escolherCertificado()
    } catch (e) {
      msgCert = { ok: false, texto: erroApi(e).message }
    }
  }

  async function importarCert(e: SubmitEvent) {
    e.preventDefault()
    msgCert = null
    try {
      await api.importarCertificado(caminhoCert, senhaCert)
      caminhoCert = ''
      senhaCert = ''
      await carregar()
      msgCert = { ok: true, texto: 'Certificado instalado.' }
    } catch (ex) {
      msgCert = { ok: false, texto: erroApi(ex).message }
    }
  }

  async function alterarSenha(e: SubmitEvent) {
    e.preventDefault()
    msgSenha = null
    if (senhaNova !== senhaConf) {
      msgSenha = { ok: false, texto: 'A confirmação não confere.' }
      return
    }
    try {
      await api.alterarSenha(senhaAtual, senhaNova)
      trocandoSenha = false
      msgSenha = { ok: true, texto: 'Senha alterada. As outras sessões foram encerradas.' }
    } catch (ex) {
      const err = erroApi(ex)
      msgSenha = {
        ok: false,
        texto: err.error === 'invalid_credentials' ? `Senha atual incorreta. ${err.tentativas_restantes ?? ''} tentativa(s) restante(s).` : err.message,
      }
    }
    senhaAtual = senhaNova = senhaConf = ''
  }

  async function sairDeTodas() {
    try {
      await api.sairDeTodas()
    } finally {
      onsair()
    }
  }

  const avisoCert = $derived(avisoCertificado(status?.certificado?.not_after))

  const situacaoServidor = $derived.by(() => {
    const s = status?.servidor
    if (!s) return '—'
    if (s.ok) return `Conectado · ${s.latency_ms} ms`
    return s.erro || 'Sem conexão'
  })

  onMount(carregar)
</script>

<h1>Configurações</h1>

<div class="grade" aria-busy={carregando}>
  {#if me}
    <section class="card">
      <div class="k">Acesso</div>
      <div class="kv"><span>Usuário</span><strong>{me.login}</strong></div>
      <div class="kv"><span>Sessão expira</span><strong>em {me.sessao_expira_dias_sem_uso} dias sem uso</strong></div>
      <div class="kv"><span>Último login</span><strong>{fmtDataHora(me.ultimo_login)}</strong></div>
      {#if trocandoSenha}
        <form class="form" onsubmit={alterarSenha}>
          <div><label class="lbl" for="sa">Senha atual</label><input class="inp" id="sa" type="password" autocomplete="current-password" bind:value={senhaAtual} required /></div>
          <div><label class="lbl" for="sn">Nova senha</label><input class="inp" id="sn" type="password" autocomplete="new-password" minlength="10" bind:value={senhaNova} required /></div>
          <div><label class="lbl" for="sc">Repita a nova senha</label><input class="inp" id="sc" type="password" autocomplete="new-password" bind:value={senhaConf} required /></div>
          <div class="acoes"><button class="btn primario" type="submit">Salvar senha</button><button class="btn" type="button" onclick={() => (trocandoSenha = false)}>Cancelar</button></div>
        </form>
      {:else}
        <div class="acoes"><button class="btn" onclick={() => { trocandoSenha = true; msgSenha = null }}>Alterar senha</button><button class="btn" onclick={sairDeTodas}>Sair de todas as sessões</button></div>
      {/if}
      {#if msgSenha}<div class={msgSenha.ok ? 'sucesso' : 'erro'} role="status">{msgSenha.texto}</div>{/if}
    </section>
  {/if}

  <section class="card">
    <div class="k">Este dispositivo</div>
    <div class="kv"><span>Nome</span><strong>{status?.dispositivo || '—'}</strong></div>
    {#if status?.certificado}
      <div class="kv"><span>Certificado</span><strong>{status.certificado.subject} · válido até {fmtMesAno(status.certificado.not_after)}</strong></div>
      <div class="kv"><span>Impressão digital</span><strong class="mono" title={status.certificado.fingerprint}>{fmtDigital(status.certificado.fingerprint)}</strong></div>
    {:else}
      <div class="kv"><span>Certificado</span><strong>{status?.cert_erro ? 'inválido' : 'não instalado'}</strong></div>
    {/if}
    {#if status?.cert_erro}<div class="erro">{status.cert_erro}</div>{/if}
    {#if avisoCert}<div class="aviso-cert" class:vencido={avisoCert.vencido} role="status">{avisoCert.texto}</div>{/if}
    <form class="form" onsubmit={importarCert}>
      <div class="acoes">
        <button class="btn" type="button" onclick={escolherCert}>Importar certificado (.p12)</button>
        {#if caminhoCert}<span class="arquivo" title={caminhoCert}>{caminhoCert.split(/[\\/]/).pop()}</span>{/if}
      </div>
      {#if caminhoCert}
        <div><label class="lbl" for="sp">Senha do certificado</label><input class="inp" id="sp" type="password" bind:value={senhaCert} /></div>
        <div class="acoes"><button class="btn primario" type="submit">Instalar</button></div>
      {/if}
    </form>
    {#if msgCert}<div class={msgCert.ok ? 'sucesso' : 'erro'} role="status">{msgCert.texto}</div>{/if}
    <div class="nota">A emissão de certificados é feita na VPS. Aqui só se instala o certificado recebido. A senha do certificado fica no Gerenciador de Credenciais do Windows.</div>
  </section>

  <section class="card">
    <div class="k">Servidor</div>
    {#if editandoServidor}
      <form class="form" onsubmit={salvarServidor}>
        <div><label class="lbl" for="url">Endereço</label><input class="inp" id="url" placeholder="https://financas.seu-dominio" bind:value={url} required /></div>
        <div><label class="lbl" for="disp">Nome deste dispositivo</label><input class="inp" id="disp" bind:value={dispositivo} /></div>
        <div class="acoes"><button class="btn primario" type="submit">Salvar</button>{#if status?.api_url}<button class="btn" type="button" onclick={() => (editandoServidor = false)}>Cancelar</button>{/if}</div>
      </form>
    {:else}
      <div class="kv"><span>Endereço</span><strong>{status?.api_url || '—'}</strong></div>
      <div class="kv"><span>Situação</span><strong class:off={status && !status.servidor.ok}>{situacaoServidor}</strong></div>
      <div class="kv"><span>Versão da API</span><strong>{status?.servidor.versao || '—'}</strong></div>
      {#if me}
        <div class="kv"><span>Último backup</span><strong class:off={backup?.ultimo && !backup.ultimo.ok}>{situacaoBackup}</strong></div>
        {#if backup?.ultimo && !backup.ultimo.ok && backup.ultimo.erro}<div class="erro">{backup.ultimo.erro}</div>{/if}
        {#if backup?.ativo}
          <div class="kv"><span>Cópia externa</span><strong class:off={backup.externo && (!backup.externo.ok || backup.externo.atrasado)} title={backup.externo?.destino}>{situacaoExterno}</strong></div>
          {#if alertaExterno}<div class="erro" role="status">{alertaExterno}</div>{/if}
        {/if}
      {/if}
      <div class="acoes"><button class="btn" onclick={() => (editandoServidor = true)}>Alterar</button><button class="btn" onclick={carregar}>Testar conexão</button>{#if me && backup?.arquivos.length}<button class="btn" onclick={baixarBackup}>Baixar cópia do banco</button>{/if}</div>
    {/if}
    {#if msgServidor}<div class={msgServidor.ok ? 'sucesso' : 'erro'} role="status">{msgServidor.texto}</div>{/if}
    {#if msgBackup}<div class={msgBackup.ok ? 'sucesso' : 'erro'} role="status">{msgBackup.texto}</div>{/if}
  </section>

  {#if me}<Dispositivos />{/if}

  {#if me}<SincronizacaoSheets />{/if}

  <section class="card">
    <div class="k">Aparência</div>
    <div class="seg" role="group" aria-label="Tema">
      {#each [['claro', 'Claro'], ['escuro', 'Escuro'], ['sistema', 'Igual ao Windows']] as [v, n]}
        <button type="button" aria-pressed={tema === v} onclick={() => escolherTema(v as Tema)}>{n}</button>
      {/each}
    </div>
    <div class="nota">A escolha fica salva neste dispositivo.</div>
  </section>

  {#if me}
    <section class="card">
      <div class="k">Cotação do dólar</div>
      <div class="kv"><span>Fonte</span><strong>PTAX venda · BCB</strong></div>
      <div class="kv"><span>Última cotação</span><strong>{cotacao ? `${fmtCotacao(cotacao.valor_e4)} em ${fmtData(cotacao.data)}` : '—'}</strong></div>
      {#if erroCotacao}<div class="erro">{erroCotacao}</div>{/if}
      <div class="nota">Sem cotação do dia (fim de semana, feriado), usa a última disponível.</div>
    </section>
  {/if}
</div>

<style>
  .grade { display: grid; grid-template-columns: repeat(auto-fit, minmax(320px, 1fr)); gap: 16px; align-items: start; }
  .acoes { display: flex; gap: 8px; flex-wrap: wrap; align-items: center; }
  .form { display: flex; flex-direction: column; gap: 14px; }
  .mono { font-family: ui-monospace, Consolas, monospace; font-size: 13px; }
  .arquivo { font-size: 13px; color: var(--texto-2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 180px; }
  .off { color: var(--erro); }
  .aviso-cert { font-size: 13px; color: var(--alerta); background: var(--aviso-fundo); padding: 10px 12px; border-radius: 2px; }
  .aviso-cert.vencido { color: var(--erro); }
</style>
