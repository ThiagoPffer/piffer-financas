export interface RegistroSinc {
  inicio: string
  fim: string
  ok: boolean
  sem_mudanca: boolean
  versao: string
  lancamentos: number
  compras: number
  divergencias: number
  erro?: string
}

export interface StatusSinc {
  disponivel: boolean
  email_servico: string
  intervalo_min: number
  config: { planilha_id: string; ativa: boolean; escolhas_salvas: boolean; versao: string }
  ultima: RegistroSinc | null
  ultima_aplicada: RegistroSinc | null
}

export const linkPlanilha = (id: string) => (id ? `https://docs.google.com/spreadsheets/d/${id}/edit` : '')
