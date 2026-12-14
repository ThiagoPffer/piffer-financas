// Tema da interface: claro, escuro ou o do sistema. Fica salvo no WebView (localStorage).
export type Tema = 'claro' | 'escuro' | 'sistema'

const CHAVE = 'piffer-financas:tema'
const escuroSistema = typeof matchMedia === 'function' ? matchMedia('(prefers-color-scheme: dark)') : null

export function temaSalvo(): Tema {
  const v = typeof localStorage !== 'undefined' ? localStorage.getItem(CHAVE) : null
  return v === 'claro' || v === 'escuro' ? v : 'sistema'
}

export function temaEfetivo(t: Tema, sistemaEscuro = !!escuroSistema?.matches): 'claro' | 'escuro' {
  return t === 'sistema' ? (sistemaEscuro ? 'escuro' : 'claro') : t
}

export function aplicarTema(t: Tema = temaSalvo()) {
  document.documentElement.dataset.tema = temaEfetivo(t)
}

export function salvarTema(t: Tema) {
  localStorage.setItem(CHAVE, t)
  aplicarTema(t)
}

escuroSistema?.addEventListener('change', () => aplicarTema())
