/** Certificado de dispositivo como a API devolve em GET /api/dispositivos. */
export interface Dispositivo {
  id: number
  nome: string
  serial: string
  impressao: string
  emitido_em: string
  expira_em: string
  revogado_em: string | null
  ultimo_acesso: string | null
  situacao: 'ativo' | 'revogado' | 'expirado'
  atual: boolean
}

/** Com quantos dias de antecedência o vencimento do certificado é avisado. */
export const DIAS_AVISO_CERTIFICADO = 30

export interface AvisoCertificado {
  vencido: boolean
  dias: number
  texto: string
}

/** Aviso de vencimento do certificado deste dispositivo (null se falta mais que o limite). */
export function avisoCertificado(notAfter: string | null | undefined, agora = new Date()): AvisoCertificado | null {
  if (!notAfter) return null
  const fim = new Date(notAfter)
  if (Number.isNaN(fim.getTime())) return null
  const dias = Math.ceil((fim.getTime() - agora.getTime()) / 86_400_000)
  if (dias > DIAS_AVISO_CERTIFICADO) return null
  if (dias <= 0) {
    return { vencido: true, dias, texto: 'O certificado deste dispositivo venceu. Emita um novo na VPS e instale em Configurações.' }
  }
  const quando = dias === 1 ? 'amanhã' : `em ${dias} dias`
  return { vencido: false, dias, texto: `O certificado deste dispositivo vence ${quando}. Emita um novo na VPS e instale em Configurações antes disso.` }
}

export const nomeSituacao = { ativo: 'Ativo', revogado: 'Revogado', expirado: 'Expirado' } as const
