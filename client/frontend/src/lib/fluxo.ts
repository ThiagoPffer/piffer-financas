export type Origem = 'manual' | 'recorrencia' | 'importado' | 'fatura'

export interface Lancamento {
  id: number
  descricao: string
  valor: number
  data: string
  competencia: string
  conta_id: number | null
  conta_nome: string | null
  beneficio: boolean
  origem: Origem
  cartao_id?: number
  recorrencia_id: number | null
  ajustado: boolean
  previsto: boolean
}

export interface Mes {
  competencia: string
  lancamentos: Lancamento[]
  resumo: { entradas: number; saidas: number; total: number; acumulado_ano: number }
  beneficio: { lancamentos: Lancamento[]; gastos: number; total: number; saldo: number }
}

export interface Linha {
  descricao: string
  valores: (number | null)[]
  previstos: boolean[]
  total: number
}

export interface BlocoAno {
  linhas: Linha[]
  totais: number[]
  total: number
}

export interface Ano {
  ano: number
  movimentacao: BlocoAno
  acumulado: number[]
  beneficio: BlocoAno
  beneficio_gastos: number[]
  beneficio_saldo: number[]
}

export const nomeOrigem: Record<Origem, string> = {
  manual: 'Manual',
  recorrencia: 'Recorrência',
  importado: 'Importado',
  fatura: 'Fatura · calculada',
}

export const mesesAbrev = ['Jan', 'Fev', 'Mar', 'Abr', 'Mai', 'Jun', 'Jul', 'Ago', 'Set', 'Out', 'Nov', 'Dez']

/** "2027-01" → "janeiro/2027" */
export function fmtCompetencia(c: string): string {
  const nomes = ['janeiro', 'fevereiro', 'março', 'abril', 'maio', 'junho', 'julho', 'agosto', 'setembro', 'outubro', 'novembro', 'dezembro']
  const [a, m] = c.split('-')
  return `${nomes[Number(m) - 1]}/${a}`
}

export function competencia(ano: number, mes: number): string {
  return `${ano}-${String(mes).padStart(2, '0')}`
}
