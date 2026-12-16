<script lang="ts">
  import { onMount } from 'svelte'
  import { api, type Me } from './lib/api'
  import { telaValida, type Tela } from './lib/telas'
  import Login from './telas/Login.svelte'
  import Menu from './componentes/Menu.svelte'
  import Configuracoes from './telas/Configuracoes.svelte'
  import Inicio from './telas/Inicio.svelte'
  import Contas from './telas/Contas.svelte'
  import RegistrarSaldos from './telas/RegistrarSaldos.svelte'
  import Fluxo from './telas/Fluxo.svelte'
  import LancamentoModal from './telas/Lancamento.svelte'
  import Cartoes from './telas/Cartoes.svelte'
  import CompraModal from './telas/Compra.svelte'
  import Recorrencias from './telas/Recorrencias.svelte'
  import Importacao from './telas/Importacao.svelte'
  import type { Lancamento } from './lib/fluxo'
  import { avisoCertificado, type AvisoCertificado } from './lib/dispositivos'

  type Fase = 'carregando' | 'login' | 'config-sem-login' | 'app'

  let fase = $state<Fase>('carregando')
  let me = $state<Me | null>(null)
  let tela = $state<Tela>('painel')
  let aviso = $state('')
  let avisoCert = $state<AvisoCertificado | null>(null)
  let registrando = $state(false)
  // Incrementado quando dados mudam fora da tela aberta (ex.: modal de saldos).
  let recarregar = $state(0)
  let lancando = $state<{ competencia?: string; lancamento?: Lancamento } | null>(null)
  const lancar = (competencia?: string, lancamento?: Lancamento) => (lancando = { competencia, lancamento })
  let comprando = $state<{ cartao?: number; compra?: number } | null>(null)
  const comprar = (cartao?: number, compra?: number) => (comprando = { cartao, compra })
  let alvoFatura = $state<{ cartao: number; competencia: string } | null>(null)
  let alvoFluxo = $state<string | null>(null)
  function verFatura(cartao: number, competencia: string) {
    alvoFatura = { cartao, competencia }
    abrir('cartoes')
  }
  function verFluxo(competencia: string) {
    alvoFluxo = competencia
    abrir('fluxo')
  }

  async function iniciar() {
    try {
      const st = await api.status()
      avisoCert = avisoCertificado(st.certificado?.not_after)
      if (telaValida(st.ultima_tela)) tela = st.ultima_tela
      if (st.token_salvo && st.servidor.ok) {
        const m = await api.retomar()
        if (m) return entrou(m, false)
      }
    } catch {
      /* cai no login */
    }
    fase = 'login'
  }

  function entrou(m: Me, voltarAoInicio = false) {
    me = m
    aviso = ''
    if (voltarAoInicio) tela = 'painel'
    fase = 'app'
  }

  function abrir(t: Tela) {
    if (t !== tela) {
      if (t !== 'cartoes') alvoFatura = null
      if (t !== 'fluxo') alvoFluxo = null
    }
    tela = t
    api.salvarUltimaTela(t)
  }

  async function sair() {
    await api.sair()
    me = null
    tela = 'painel'
    api.salvarUltimaTela('painel')
    fase = 'login'
  }

  onMount(() => {
    iniciar()
    // Sessão expirada: volta ao login e reabre a última tela depois.
    return api.aoExpirarSessao(() => {
      me = null
      aviso = 'Sua sessão expirou. Entre novamente para continuar.'
      fase = 'login'
    })
  })
</script>

{#if fase === 'carregando'}
  <div class="carregando" aria-busy="true">Carregando…</div>
{:else if fase === 'login'}
  <Login {aviso} onentrar={(m) => entrou(m)} onconfigurar={() => (fase = 'config-sem-login')} />
{:else if fase === 'config-sem-login'}
  <main class="conteudo solo">
    <button class="btn link" onclick={() => (fase = 'login')}>← Voltar ao login</button>
    <Configuracoes me={null} onsair={sair} />
  </main>
{:else if me}
  <div class="casca">
    <Menu ativa={tela} login={me.login} onabrir={abrir} onsair={sair} />
    <main class="conteudo">
      {#if avisoCert && tela !== 'config'}
        <div class="aviso-cert" class:vencido={avisoCert.vencido} role="status">
          <span>{avisoCert.texto}</span>
          <button class="btn link" onclick={() => abrir('config')}>Abrir Configurações</button>
        </div>
      {/if}
      {#if tela === 'config'}
        <Configuracoes {me} onsair={sair} />
      {:else if tela === 'painel'}
        <Inicio login={me.login} onregistrar={() => (registrando = true)} onlancar={() => lancar()} onabrir={abrir} {recarregar} />
      {:else if tela === 'contas'}
        <Contas onregistrar={() => (registrando = true)} onabrir={abrir} {recarregar} />
      {:else if tela === 'fluxo'}
        {#key alvoFluxo}<Fluxo onlancar={lancar} oncompra={() => comprar()} onfatura={verFatura} alvo={alvoFluxo} {recarregar} />{/key}
      {:else if tela === 'cartoes'}
        {#key alvoFatura}<Cartoes alvo={alvoFatura} oncompra={comprar} onfluxo={verFluxo} {recarregar} />{/key}
      {:else if tela === 'recorrencias'}
        {#key recarregar}<Recorrencias onfluxo={verFluxo} />{/key}
      {:else if tela === 'importacao'}
        <Importacao onfluxo={verFluxo} />
      {/if}
    </main>
  </div>
  {#if lancando}
    <LancamentoModal lancamento={lancando.lancamento} competenciaPadrao={lancando.competencia} onfechar={() => (lancando = null)} onsalvo={() => { lancando = null; recarregar++ }} />
  {/if}
  {#if comprando}
    <CompraModal compraId={comprando.compra} cartaoPadrao={comprando.cartao} onfechar={() => (comprando = null)} onsalvo={() => { comprando = null; recarregar++ }} />
  {/if}
  {#if registrando}
    <RegistrarSaldos onfechar={() => (registrando = false)} onsalvo={() => { registrando = false; recarregar++ }} />
  {/if}
{/if}

<style>
  .carregando { height: 100%; display: grid; place-items: center; color: var(--texto-3); }
  .casca { display: flex; height: 100%; overflow: hidden; }
  .conteudo { flex: 1; min-width: 0; padding: 28px 32px; display: flex; flex-direction: column; gap: 18px; overflow: auto; }
  .conteudo > :global(*) { flex-shrink: 0; }
  .aviso-cert { display: flex; gap: 12px; align-items: center; justify-content: space-between; font-size: 13px; color: var(--alerta); background: var(--aviso-fundo); padding: 10px 14px; border-radius: 2px; }
  .aviso-cert.vencido { color: var(--erro); }
  .solo { max-width: 1100px; margin: 0 auto; width: 100%; }
  .solo > :global(.btn.link) { align-self: flex-start; }
</style>
