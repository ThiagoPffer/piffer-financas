const dataHora = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short', timeStyle: 'short' })
const mesAno = new Intl.DateTimeFormat('pt-BR', { month: '2-digit', year: 'numeric' })

export function fmtDataHora(v?: string | null): string {
  return v ? dataHora.format(new Date(v)) : '—'
}

export function fmtMesAno(v?: string | null): string {
  return v ? mesAno.format(new Date(v)) : '—'
}

/** Impressão digital abreviada: 4 primeiros e 4 últimos bytes. */
export function fmtDigital(hex?: string): string {
  if (!hex) return '—'
  const par = (s: string) => s.match(/../g)!.join(':').toUpperCase()
  return `${par(hex.slice(0, 8))}…${par(hex.slice(-8))}`
}

/** "2026-12-13" → "13/12/2026" (sem fuso: a data já é local). */
export function fmtData(d?: string | null): string {
  if (!d) return '—'
  const [a, m, dia] = d.split('-')
  return `${dia}/${m}/${a}`
}

/** "2026-12-13" → "13/12" */
export function fmtDiaMes(d: string): string {
  const [, m, dia] = d.split('-')
  return `${dia}/${m}`
}

const nomesMes = ['janeiro', 'fevereiro', 'março', 'abril', 'maio', 'junho', 'julho', 'agosto', 'setembro', 'outubro', 'novembro', 'dezembro']
const abrevMes = ['jan', 'fev', 'mar', 'abr', 'mai', 'jun', 'jul', 'ago', 'set', 'out', 'nov', 'dez']

/** "2027-01" → "jan/27" */
export function fmtMesCurto(mes: string): string {
  const [a, m] = mes.split('-')
  return `${abrevMes[Number(m) - 1]}/${a.slice(2)}`
}

/** Data de hoje (local) em AAAA-MM-DD. */
export function hojeISO(): string {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

export function nomeMes(m: number): string {
  return nomesMes[m]
}

/** Dias inteiros entre a data ISO e hoje. */
export function diasDesde(d: string): number {
  const [a, m, dia] = d.split('-').map(Number)
  const ms = new Date().setHours(0, 0, 0, 0) - new Date(a, m - 1, dia).getTime()
  return Math.round(ms / 86_400_000)
}
