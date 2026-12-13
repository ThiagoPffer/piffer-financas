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
