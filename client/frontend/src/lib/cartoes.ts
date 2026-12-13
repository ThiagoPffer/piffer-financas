export interface Cartao {
  id: number
  nome: string
  dia_fechamento: number
  dia_vencimento: number
  conta_id: number | null
  conta_nome: string | null
  arquivado_em: string | null
}

export interface Fatura {
  competencia: string
  periodo_inicio: string
  periodo_fim: string
  vencimento: string
}

export interface ItemFatura {
  compra_id: number
  data: string
  descricao: string
  n: number
  parcelas: number
  valor: number
}

export interface DetalheFatura {
  cartao: Cartao
  fatura: Fatura
  situacao: 'aberta' | 'fechada'
  itens: ItemFatura[]
  total: number
  comprometido: { competencia: string; total: number }[]
}

export interface ResumoFatura {
  cartao: Cartao
  fatura: Fatura
  situacao: 'aberta' | 'fechada'
  total: number
  itens: number
}

export interface Parcela {
  n: number
  valor: number
  fatura: string
}

export interface Compra {
  id: number
  cartao_id: number
  descricao: string
  data: string
  valor_total: number
  parcelas: number
  primeira_fatura: string
  origem: string
  lista_parcelas: Parcela[]
}

/** "2027-01-10T00:00:00Z" → "10/01" */
export function diaMesISO(t: string): string {
  return `${t.slice(8, 10)}/${t.slice(5, 7)}`
}

/** "2027-01-10T00:00:00Z" → "10/01/2027" */
export function dataISO(t: string): string {
  return `${t.slice(8, 10)}/${t.slice(5, 7)}/${t.slice(0, 4)}`
}

export const dd = (n: number) => String(n).padStart(2, '0')
