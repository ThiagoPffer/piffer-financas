export type TipoConta = 'corrente' | 'investimento' | 'nao_liquido' | 'beneficio'

export interface Conta {
  id: number
  nome: string
  tipo: TipoConta
  moeda: 'BRL' | 'USD'
  soma_total: boolean
  ordem: number
  arquivada_em: string | null
  saldo: number | null
  data_saldo: string | null
  saldo_brl?: number
}

export interface Cotacao {
  moeda: string
  data: string
  valor_e4: number
  fonte: string
}

export interface Registro {
  id: number
  conta_id: number
  data: string
  valor: number
  variacao: number | null
  origem: 'manual' | 'importado'
}

export interface Totais {
  data: string
  liquido: number
  nao_liquido: number
  usd: number
  beneficio: number
  contas_liquido: number
  ultimo_registro?: string
}

export interface Patrimonio {
  atual: Totais
  mes_anterior: Totais
  usd_em_brl: number | null
  cotacao_usd: Cotacao | null
  serie: { mes: string; liquido: number; nao_liquido: number }[]
}

export const nomeTipo: Record<TipoConta, string> = {
  corrente: 'Corrente',
  investimento: 'Investimento',
  nao_liquido: 'Não-líquido',
  beneficio: 'Benefício',
}

export type Grupo = 'liquido' | 'nao_liquido' | 'outros'

/** Grupo da tela de contas, como na planilha. */
export function grupo(c: Conta): Grupo {
  if (c.moeda === 'USD' || c.tipo === 'beneficio') return 'outros'
  return c.tipo === 'nao_liquido' ? 'nao_liquido' : 'liquido'
}

export function descricaoTipo(c: Conta): string {
  if (c.moeda === 'USD') return 'Moeda · USD'
  return nomeTipo[c.tipo]
}
