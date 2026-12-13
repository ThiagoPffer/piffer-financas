export interface Versao {
  a_partir_de: string
  descricao: string
  valor: number
  conta_id: number | null
  dia: number
  variavel: boolean
}

export interface Recorrencia {
  id: number
  descricao: string
  valor: number
  conta_id: number | null
  conta_nome: string | null
  beneficio: boolean
  dia: number
  variavel: boolean
  inicio: string
  fim: string | null
  pausada_em: string | null
  situacao: 'ativa' | 'pausada' | 'encerrada'
  proxima_mudanca: Versao | null
}

/** "2027-01" → "01/2027" */
export function mesBarra(c: string): string {
  return `${c.slice(5, 7)}/${c.slice(0, 4)}`
}

export function vigencia(r: Recorrencia, mesAtual: string): string {
  if (r.fim) return `até ${mesBarra(r.fim)}`
  if (r.inicio > mesAtual) return `a partir de ${mesBarra(r.inicio)}`
  return `desde ${mesBarra(r.inicio)}`
}

export const nomeSituacao = { ativa: 'Ativa', pausada: 'Pausada', encerrada: 'Encerrada' } as const
