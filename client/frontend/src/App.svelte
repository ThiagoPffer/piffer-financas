<script lang="ts">
  import { onMount } from 'svelte'
  import { api, type Me } from './lib/api'
  import { telaValida, type Tela } from './lib/telas'
  import Login from './telas/Login.svelte'
  import Menu from './componentes/Menu.svelte'
  import Configuracoes from './telas/Configuracoes.svelte'
  import EmBreve from './telas/EmBreve.svelte'
  import Inicio from './telas/Inicio.svelte'
  import Contas from './telas/Contas.svelte'
  import RegistrarSaldos from './telas/RegistrarSaldos.svelte'
  import Fluxo from './telas/Fluxo.svelte'
  import LancamentoModal from './telas/Lancamento.svelte'
  import type { Lancamento } from './lib/fluxo'

  type Fase = 'carregando' | 'login' | 'config-sem-login' | 'app'

  let fase = $state<Fase>('carregando')
  let me = $state<Me | null>(null)
  let tela = $state<Tela>('painel')
  let aviso = $state('')
  let registrando = $state(false)
  // Incrementado quando dados mudam fora da tela aberta (ex.: modal de saldos).
  let recarregar = $state(0)
  let lancando = $state<{ competencia?: string; lancamento?: Lancamento } | null>(null)
  const lancar = (competencia?: string, lancamento?: Lancamento) => (lancando = { competencia, lancamento })

  async function iniciar() {
    try {
      const st = await api.status()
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
      {#if tela === 'config'}
        <Configuracoes {me} onsair={sair} />
      {:else if tela === 'painel'}
        <Inicio login={me.login} onregistrar={() => (registrando = true)} onlancar={() => lancar()} onabrir={abrir} {recarregar} />
      {:else if tela === 'contas'}
        <Contas onregistrar={() => (registrando = true)} onabrir={abrir} {recarregar} />
      {:else if tela === 'fluxo'}
        <Fluxo onlancar={lancar} {recarregar} />
      {:else}
        <EmBreve {tela} />
      {/if}
    </main>
  </div>
  {#if lancando}
    <LancamentoModal lancamento={lancando.lancamento} competenciaPadrao={lancando.competencia} onfechar={() => (lancando = null)} onsalvo={() => { lancando = null; recarregar++ }} />
  {/if}
  {#if registrando}
    <RegistrarSaldos onfechar={() => (registrando = false)} onsalvo={() => { registrando = false; recarregar++ }} />
  {/if}
{/if}

<style>
  .carregando { height: 100%; display: grid; place-items: center; color: var(--texto-3); }
  .casca { display: flex; min-height: 100%; }
  .conteudo { flex: 1; min-width: 0; padding: 28px 32px; display: flex; flex-direction: column; gap: 18px; overflow: auto; }
  .solo { max-width: 1100px; margin: 0 auto; width: 100%; }
  .solo > :global(.btn.link) { align-self: flex-start; }
</style>
