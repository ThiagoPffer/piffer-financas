export interface PropConta {
  nome: string
  tipo: 'corrente' | 'investimento' | 'nao_liquido' | 'beneficio'
  moeda: 'BRL' | 'USD'
  saldo: number
  conta_id: number | null
  historico?: number
}

export interface PropCartao {
  nome: string
  cartao_id: number | null
  dia_fechamento: number
  dia_vencimento: number
  conta_id: number | null
  compras: number
}

export interface PropDescricao {
  chave: string
  descricao: string
  bloco: 'movimentacao' | 'beneficio' | 'fatura' | 'cartao'
  tipo: 'avulso' | 'recorrencia' | 'ignorar' | 'fatura' | 'parcela' | 'compra'
  cartao?: string
  parcelas?: number
  ocorrencias: number
  ultimo_valor: number
  variavel: boolean
  sugerida: boolean
  conta_id: number | null
  dia?: number
  dia_planilha?: boolean
}

export interface Analise {
  abas: string[]
  inicio: string
  fim: string
  data_saldos: string
  contas: PropConta[]
  cartoes: PropCartao[]
  beneficio: { conta_id: number | null; nome: string; usado: boolean }
  descricoes: PropDescricao[]
  contadores: Contadores
  ja_importado: boolean
  avisos: string[]
}

export interface Contadores {
  contas: number
  saldos: number
  lancamentos: number
  compras: number
  recorrencias: number
}

export interface Resultado extends Contadores {
  contas_criadas: number
  cartoes_criados: number
  meses_conferidos: number
  divergencias: { competencia: string; planilha: number; sistema: number }[]
  avisos?: string[]
  historico_id?: number
  recorrencias_criadas?: RecImportada[]
}

/** Recorrência criada pela importação, revisada em lote no fim do assistente. */
export interface RecImportada {
  id: number
  chave: string
  descricao: string
  valor: number
  dia: number
  inicio: string
  meses: number
  variavel: boolean
}

/** Escolha de uma descrição como vai no pedido de importação. */
export interface EscDescricao {
  chave: string
  tipo: string
  conta_id?: number | null
  conta_nome?: string
  dia?: number
}

/** Decisão da revisão: manter (com o dia) ou descartar (vira lançamento avulso). */
export interface Revisao {
  manter: boolean
  dia: number
}

/** Aplica a revisão às escolhas: descartadas viram avulso; mantidas recebem o dia. Devolve se algo mudou. */
export function aplicarRevisao(descricoes: EscDescricao[], criadas: RecImportada[], rev: Record<string, Revisao>): { descricoes: EscDescricao[]; mudou: boolean } {
  const porChave = new Map(criadas.map((c) => [c.chave, c]))
  let mudou = false
  const out = descricoes.map((d) => {
    const c = porChave.get(d.chave)
    const r = rev[d.chave]
    if (!c || !r) return d
    if (!r.manter) {
      mudou = true
      return { ...d, tipo: 'avulso', dia: undefined }
    }
    if (r.dia !== c.dia) {
      mudou = true
      return { ...d, tipo: 'recorrencia', dia: r.dia }
    }
    return d
  })
  // Descrição sugerida que não veio nas escolhas (o servidor usou a sugestão): acrescenta.
  for (const c of criadas) {
    const r = rev[c.chave]
    if (!r || out.some((d) => d.chave === c.chave)) continue
    if (!r.manter || r.dia !== c.dia) {
      mudou = true
      out.push(r.manter ? { chave: c.chave, tipo: 'recorrencia', dia: r.dia } : { chave: c.chave, tipo: 'avulso' })
    }
  }
  return { descricoes: out, mudou }
}


// Registro do histórico de importações (assistente ou sincronização com o Sheets).
export interface Historico {
  id: number
  criado_em: string
  origem: 'arquivo' | 'sheets'
  arquivo: string
  substituiu: boolean
  inicio: string
  fim: string
  divergencias: number
  resultado?: Resultado
}

export const nomeOrigemImportacao = { arquivo: 'Arquivo .xlsx', sheets: 'Google Sheets' } as const

export function fmtDataHora(iso: string): string {
  const d = new Date(iso)
  if (isNaN(d.getTime())) return iso
  return d.toLocaleString('pt-BR', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' })
}

export const nomeTipoConta = { corrente: 'Corrente', investimento: 'Investimento', nao_liquido: 'Não-líquido', beneficio: 'Benefício' } as const
