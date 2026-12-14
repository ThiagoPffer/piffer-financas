<script lang="ts">
  import { onMount } from 'svelte'
  import { api, erroApi } from '../lib/api'
  import { fmtDataHora } from '../lib/formato'
  import { linkPlanilha, type StatusSinc } from '../lib/sincronizacao'

  let st = $state<StatusSinc | null>(null)
  let planilha = $state('')
  let ativa = $state(false)
  let msg = $state<{ ok: boolean; texto: string } | null>(null)
  let ocupado = $state(false)

  async function carregar() {
    try {
      st = await api.req<StatusSinc>('GET', '/api/sincronizacao')
      planilha = linkPlanilha(st.config.planilha_id)
      ativa = st.config.ativa
    } catch (e) {
      msg = { ok: false, texto: erroApi(e).message }
    }
  }

  async function salvar(e: SubmitEvent) {
    e.preventDefault()
    msg = null
    try {
      await api.req('PUT', '/api/sincronizacao', { planilha: planilha.trim(), ativa })
      msg = { ok: true, texto: 'Configuração salva.' }
      await carregar()
    } catch (err) {
      msg = { ok: false, texto: erroApi(err).message }
    }
  }

  async function sincronizar() {
    msg = null
    ocupado = true
    try {
      const r = await api.req<{ lancamentos: number; compras: number; divergencias: number }>('POST', '/api/sincronizacao/executar')
      msg = { ok: true, texto: `Sincronizado: ${r.lancamentos} lançamentos, ${r.compras} compras${r.divergencias ? `, ${r.divergencias} meses com TOTAL diferente da planilha` : ''}.` }
    } catch (err) {
      msg = { ok: false, texto: erroApi(err).message }
    }
    ocupado = false
    await carregar()
  }

  const situacao = $derived.by(() => {
    const u = st?.ultima
    if (!u) return 'ainda não rodou'
    if (!u.ok) return `${fmtDataHora(u.inicio)} · falhou`
    if (u.sem_mudanca) return `${fmtDataHora(u.inicio)} · sem mudanças`
    return `${fmtDataHora(u.inicio)} · ${u.lancamentos} lançamentos`
  })

  onMount(carregar)
</script>

<section class="card">
  <div class="k">Google Sheets</div>
  {#if st && !st.disponivel}
    <div class="nota">A sincronização está desligada no servidor: falta a credencial do Google (FIN_GOOGLE_CREDENCIAIS). O passo a passo está em deploy/README.md.</div>
  {:else if st}
    <form class="form" onsubmit={salvar}>
      <div><label class="lbl" for="planilha">Link da planilha</label><input class="inp" id="planilha" placeholder="https://docs.google.com/spreadsheets/d/…" bind:value={planilha} /></div>
      <label class="check"><input type="checkbox" bind:checked={ativa} /> {`Sincronizar automaticamente (a cada ${st.intervalo_min} min)`}</label>
      <div class="acoes">
        <button class="btn primario" type="submit">Salvar</button>
        <button class="btn" type="button" onclick={sincronizar} disabled={ocupado || !st.config.planilha_id || !st.config.escolhas_salvas}>{ocupado ? 'Sincronizando…' : 'Sincronizar agora'}</button>
      </div>
    </form>
    <div class="kv"><span>Compartilhar com</span><strong class="mono" title="Compartilhe a planilha com este e-mail, como Leitor">{st.email_servico}</strong></div>
    <div class="kv"><span>Última verificação</span><strong class:off={st.ultima && !st.ultima.ok}>{situacao}</strong></div>
    {#if st.ultima_aplicada}<div class="kv"><span>Última mudança aplicada</span><strong>{fmtDataHora(st.ultima_aplicada.inicio)}</strong></div>{/if}
    {#if st.ultima && !st.ultima.ok && st.ultima.erro}<div class="erro">{st.ultima.erro}</div>{/if}
    {#if !st.config.escolhas_salvas}<div class="aviso">Faça a primeira importação pelo assistente (Importar planilha). As escolhas de lá valem para as sincronizações.</div>{/if}
    <div class="nota">A planilha é a fonte: a cada mudança nela, lançamentos, compras e recorrências importados são substituídos. O que você lançou à mão no sistema fica.</div>
  {/if}
  {#if msg}<div class={msg.ok ? 'sucesso' : 'erro'} role="status">{msg.texto}</div>{/if}
</section>

<style>
  .form { display: flex; flex-direction: column; gap: 14px; }
  .acoes { display: flex; gap: 8px; flex-wrap: wrap; }
  .check { display: flex; gap: 8px; align-items: center; font-size: 14px; color: var(--texto-2); }
  .mono { font-family: ui-monospace, Consolas, monospace; font-size: 12px; overflow-wrap: anywhere; }
  .off { color: var(--erro); }
  .aviso { font-size: 13px; background: var(--aviso-fundo); border: 1px solid var(--aviso-borda); border-radius: 2px; padding: 8px 12px; }
</style>
