// Valores sempre em centavos inteiros (como na API).
const num = new Intl.NumberFormat('pt-BR', { minimumFractionDigits: 2, maximumFractionDigits: 2 })

/** 142300 → "1.423,00" */
export function fmtNum(c: number): string {
  return num.format(c / 100).replace('-', '−')
}

/** 142300 → "R$ 1.423,00"; negativos com sinal antes: "− R$ 35,56" */
export function fmtMoeda(c: number | null | undefined, moeda = 'BRL'): string {
  if (c === null || c === undefined) return '—'
  const s = moeda === 'USD' ? 'US$' : 'R$'
  return c < 0 ? `− ${s} ${num.format(-c / 100)}` : `${s} ${num.format(c / 100)}`
}

/** Variação com sinal explícito: "+187,00", "−251,00", "—" para nulo/zero opcional. */
export function fmtVar(c: number | null | undefined): string {
  if (c === null || c === undefined) return '—'
  if (c === 0) return '0,00'
  return (c > 0 ? '+' : '−') + num.format(Math.abs(c) / 100)
}

/** Converte texto digitado ("1.610,00", "1610", "-12,5", "R$ 3,4") em centavos; null se inválido ou vazio. */
export function parseDinheiro(txt: string): number | null {
  let t = txt.trim().replace(/R\$|US\$|\s/g, '').replace('−', '-')
  if (!t) return null
  const neg = t.startsWith('-')
  if (neg) t = t.slice(1)
  if (!/^[\d.,]+$/.test(t)) return null
  // Vírgula é o separador decimal; pontos são de milhar.
  // Sem vírgula e com um único ponto seguido de 1-2 dígitos, trata o ponto como decimal.
  if (!t.includes(',') && /^\d+\.\d{1,2}$/.test(t)) t = t.replace('.', ',')
  const [int, dec = ''] = t.split(',')
  if (dec.length > 2 || t.split(',').length > 2) return null
  const inteiro = int.replace(/\./g, '')
  if (!/^\d+$/.test(inteiro || '0')) return null
  const c = Number(inteiro || '0') * 100 + Number((dec + '00').slice(0, 2))
  return neg ? -c : c
}

/** Cotação 4 casas: 55012 → "5,5012" */
export function fmtCotacao(e4: number): string {
  return new Intl.NumberFormat('pt-BR', { minimumFractionDigits: 2, maximumFractionDigits: 4 }).format(e4 / 10000)
}

/** Percentual com sinal: 0.0123 → "+1,2%" */
export function fmtPct(x: number): string {
  const s = new Intl.NumberFormat('pt-BR', { maximumFractionDigits: 1, minimumFractionDigits: 1 }).format(Math.abs(x) * 100)
  return (x >= 0 ? '+' : '−') + s + '%'
}
