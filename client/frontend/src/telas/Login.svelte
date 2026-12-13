<script lang="ts">
  import { onMount, onDestroy } from 'svelte'
  import { api, erroApi, type Me, type Status } from '../lib/api'

  let { aviso = '', onentrar, onconfigurar }: {
    aviso?: string
    onentrar: (m: Me) => void
    onconfigurar: () => void
  } = $props()

  let status = $state<Status | null>(null)
  let verificando = $state(true)
  let usuario = $state('')
  let senha = $state('')
  let manter = $state(false)
  let enviando = $state(false)
  let erro = $state('')
  let bloqueadoAte = $state<Date | null>(null)
  let agora = $state(Date.now())
  let relogio: ReturnType<typeof setInterval> | undefined

  const bloqueado = $derived(bloqueadoAte !== null && bloqueadoAte.getTime() > agora)
  const restante = $derived.by(() => {
    if (!bloqueadoAte) return ''
    const s = Math.max(0, Math.ceil((bloqueadoAte.getTime() - agora) / 1000))
    return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
  })
  const pronto = $derived(!!status?.servidor.ok)
  const podeEntrar = $derived(pronto && !bloqueado && !enviando && usuario.trim() !== '' && senha !== '')

  const situacao = $derived.by(() => {
    if (verificando) return { ok: false, neutro: true, texto: 'Verificando conexão…' }
    if (!status) return { ok: false, texto: 'Não foi possível verificar a conexão' }
    if (!status.api_url) return { ok: false, texto: 'Servidor não configurado' }
    if (status.cert_erro) return { ok: false, texto: 'Certificado do dispositivo inválido' }
    if (!status.certificado && !status.servidor.ok) return { ok: false, texto: 'Sem certificado do dispositivo' }
    if (status.servidor.cod_erro === 'certificado') return { ok: false, texto: 'Servidor recusou o certificado' }
    if (!status.servidor.ok) return { ok: false, texto: 'Servidor fora do ar' }
    return { ok: true, texto: status.certificado ? 'Certificado do dispositivo válido · servidor conectado' : 'Servidor conectado' }
  })

  async function verificar() {
    verificando = true
    try {
      status = await api.status()
      if (!usuario) usuario = status.usuario ?? ''
    } catch {
      status = null
    }
    verificando = false
  }

  async function entrar(e: SubmitEvent) {
    e.preventDefault()
    if (!podeEntrar) return
    enviando = true
    erro = ''
    try {
      const me = await api.entrar(usuario.trim(), senha, manter)
      senha = ''
      onentrar(me)
    } catch (ex) {
      const err = erroApi(ex)
      senha = ''
      if (err.error === 'locked') {
        bloqueadoAte = err.bloqueado_ate ? new Date(err.bloqueado_ate) : new Date(Date.now() + 15 * 60_000)
        erro = 'Muitas tentativas incorretas. O acesso foi bloqueado por 15 minutos.'
      } else if (err.error === 'invalid_credentials') {
        const n = err.tentativas_restantes
        erro = n !== undefined ? `Usuário ou senha incorretos. ${n} ${n === 1 ? 'tentativa restante' : 'tentativas restantes'}.` : 'Usuário ou senha incorretos.'
      } else {
        erro = err.message
        verificar()
      }
    }
    enviando = false
  }

  onMount(() => {
    verificar()
    relogio = setInterval(() => (agora = Date.now()), 1000)
  })
  onDestroy(() => clearInterval(relogio))
</script>

<div class="tela">
  <section class="lado">
    <div class="marca"><strong>piffer</strong><span>finanças</span></div>
    <div class="chamada">
      <h1>Seu patrimônio, mês a mês, num só lugar.</h1>
      <p>Saldos, fluxo, cartões e recorrências que antes viviam na planilha.</p>
    </div>
  </section>

  <section class="area">
    <form onsubmit={entrar}>
      <div>
        <h2>Acessar</h2>
        <div class="sub">Entre com seu usuário e senha</div>
      </div>
      {#if aviso}<div class="aviso" role="status">{aviso}</div>{/if}
      <div>
        <label class="lbl" for="usuario">Usuário</label>
        <input class="inp" id="usuario" autocomplete="username" bind:value={usuario} disabled={bloqueado || !pronto} />
      </div>
      <div>
        <label class="lbl" for="senha">Senha</label>
        <input class="inp" id="senha" type="password" autocomplete="current-password" bind:value={senha} disabled={bloqueado || !pronto}
          aria-invalid={erro ? 'true' : undefined} aria-describedby={erro ? 'erro-login' : undefined} />
        {#if erro}<div class="erro" id="erro-login" role="alert">{erro}{#if bloqueado} Tente de novo em {restante}.{/if}</div>{/if}
      </div>
      <label class="manter"><input type="checkbox" bind:checked={manter} disabled={bloqueado || !pronto} /> Manter conectado neste computador</label>
      <button class="btn primario entrar" type="submit" disabled={!podeEntrar}>{enviando ? 'Entrando…' : 'Entrar'}</button>
      <div class="situacao">
        <span class="ponto" class:ok={situacao.ok} class:neutro={situacao.neutro}></span>
        <span>{situacao.texto}</span>
        {#if !verificando && !situacao.ok}
          <button type="button" class="btn link" onclick={verificar}>Tentar de novo</button>
          <span aria-hidden="true">·</span>
          <button type="button" class="btn link" onclick={onconfigurar}>Configurações</button>
        {/if}
      </div>
    </form>
  </section>
</div>

<style>
  .tela { min-height: 100%; display: flex; flex-wrap: wrap; background: var(--fundo); }
  .lado { flex: 1 1 520px; background: var(--marinho); color: #fff; padding: 56px 64px; display: flex; flex-direction: column; gap: 32px; }
  .marca { display: flex; align-items: baseline; gap: 6px; }
  .marca strong { font-size: 26px; font-weight: 600; letter-spacing: -.02em; }
  .marca span { font-size: 18px; font-weight: 300; color: var(--menu-texto-2); }
  .chamada { flex: 1; display: flex; flex-direction: column; justify-content: center; gap: 16px; max-width: 460px; }
  .chamada h1 { font-size: 40px; line-height: 1.15; color: #fff; }
  .chamada p { margin: 0; font-size: 17px; font-weight: 300; color: var(--menu-texto); line-height: 1.5; }
  .area { flex: 1 1 420px; display: flex; align-items: center; justify-content: center; padding: 48px 32px; }
  form { width: 100%; max-width: 380px; background: #fff; padding: 40px; box-shadow: 0 2px 12px rgba(10,31,68,.08); border-radius: 4px; display: flex; flex-direction: column; gap: 24px; }
  h2 { margin: 0; font-size: 24px; font-weight: 400; color: var(--marinho); }
  .sub { font-size: 14px; color: var(--texto-3); margin-top: 4px; }
  .aviso { font-size: 13px; color: var(--alerta); background: #fff6ed; padding: 10px 12px; border-radius: 2px; }
  .erro { margin-top: 8px; }
  .manter { display: flex; gap: 8px; align-items: center; font-size: 13px; color: var(--texto-2); }
  .entrar { height: 48px; font-size: 15px; }
  .situacao { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; font-size: 12px; color: var(--texto-3); }
  .situacao .btn.link { font-size: 12px; }
  .ponto { width: 8px; height: 8px; border-radius: 50%; background: var(--erro); }
  .ponto.ok { background: var(--ok); }
  .ponto.neutro { background: var(--borda-campo); }
</style>
