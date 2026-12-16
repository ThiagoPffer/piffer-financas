<script lang="ts">
  import { onMount } from 'svelte'
  import { api, erroApi } from '../lib/api'
  import { fmtDataHora, fmtMesAno } from '../lib/formato'
  import { nomeSituacao, type Dispositivo } from '../lib/dispositivos'

  let lista = $state<Dispositivo[]>([])
  let erro = $state('')
  let msg = $state('')
  let revogando = $state<number | null>(null)
  let verRevogados = $state(false)

  const visiveis = $derived(verRevogados ? lista : lista.filter((d) => d.situacao === 'ativo'))
  const ocultos = $derived(lista.length - lista.filter((d) => d.situacao === 'ativo').length)

  async function carregar() {
    try {
      lista = await api.req<Dispositivo[]>('GET', '/api/dispositivos')
      erro = ''
    } catch (e) {
      erro = erroApi(e).message
    }
  }

  async function revogar(d: Dispositivo) {
    msg = ''
    try {
      await api.req('POST', `/api/dispositivos/${d.id}/revogar`)
      msg = `${d.nome} revogado. A API já recusa esse certificado; na VPS, rode "sudo nginx -s reload" para o nginx recusar também.`
      revogando = null
      await carregar()
    } catch (e) {
      erro = erroApi(e).message
    }
  }

  onMount(carregar)
</script>

<section class="card">
  <div class="k">Dispositivos</div>
  {#if visiveis.length === 0 && !erro}
    <div class="nota">Nenhum certificado emitido pela VPS ainda.</div>
  {/if}
  {#each visiveis as d (d.id)}
    <div class="disp" class:inativo={d.situacao !== 'ativo'}>
      <div class="linha">
        <strong>{d.nome}</strong>
        {#if d.atual}<span class="tag ok">este dispositivo</span>{/if}
        {#if d.situacao !== 'ativo'}<span class="tag">{nomeSituacao[d.situacao]}</span>{/if}
      </div>
      <div class="det">
        Emitido em {fmtDataHora(d.emitido_em)} · válido até {fmtMesAno(d.expira_em)} · último acesso {d.ultimo_acesso ? fmtDataHora(d.ultimo_acesso) : 'nunca'}
        {#if d.revogado_em}· revogado em {fmtDataHora(d.revogado_em)}{/if}
      </div>
      {#if d.situacao === 'ativo' && !d.atual}
        {#if revogando === d.id}
          <div class="acoes">
            <span class="det">Revogar {d.nome}? Ele deixa de acessar o sistema.</span>
            <button class="btn pequeno perigo" onclick={() => revogar(d)}>Confirmar revogação</button>
            <button class="btn pequeno" onclick={() => (revogando = null)}>Cancelar</button>
          </div>
        {:else}
          <div class="acoes"><button class="btn pequeno" onclick={() => { revogando = d.id; msg = '' }}>Revogar</button></div>
        {/if}
      {/if}
    </div>
  {/each}
  {#if ocultos > 0}
    <button class="btn link" onclick={() => (verRevogados = !verRevogados)}>{verRevogados ? 'Ocultar' : 'Mostrar'} revogados e expirados ({ocultos})</button>
  {/if}
  {#if msg}<div class="sucesso" role="status">{msg}</div>{/if}
  {#if erro}<div class="erro" role="status">{erro}</div>{/if}
  <div class="nota">Novos certificados são emitidos na VPS (api pki emitir). O último acesso é atualizado a cada 5 minutos de uso.</div>
</section>

<style>
  .disp { display: flex; flex-direction: column; gap: 6px; padding-bottom: 10px; border-bottom: 1px solid var(--linha); }
  .disp.inativo strong { color: var(--texto-3); }
  .linha { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; font-size: 14px; }
  .det { font-size: 12px; color: var(--texto-3); }
  .acoes { display: flex; gap: 8px; flex-wrap: wrap; align-items: center; }
  .tag { font-size: 12px; color: var(--texto-2); background: var(--realce); padding: 3px 8px; border-radius: 2px; }
  .tag.ok { color: var(--ok-texto); background: var(--ok-fundo); }
  .perigo { color: var(--erro); border-color: var(--erro); }
</style>
