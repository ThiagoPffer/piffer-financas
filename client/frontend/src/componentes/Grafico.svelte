<script lang="ts">
  // Gráfico de linhas simples em SVG. Valores em centavos.
  export interface Serie {
    nome: string
    cor: string
    tracejado?: boolean
    valores: (number | null)[]
  }

  let { series, rotulos, altura = 200, rotulo = 'Gráfico' }: {
    series: Serie[]
    rotulos: string[]
    altura?: number
    rotulo?: string
  } = $props()

  const L = 800
  const M = { t: 12, r: 28, b: 26, l: 64 }

  const escala = $derived.by(() => {
    const vals = series.flatMap((s) => s.valores.filter((v): v is number => v !== null))
    if (!vals.length) return null
    let min = Math.min(...vals)
    let max = Math.max(...vals)
    if (min === max) {
      min -= Math.abs(min) * 0.1 || 100
      max += Math.abs(max) * 0.1 || 100
    }
    const folga = (max - min) * 0.08
    return { min: min - folga, max: max + folga }
  })

  const n = $derived(rotulos.length)
  const x = (i: number) => M.l + (n <= 1 ? 0 : (i * (L - M.l - M.r)) / (n - 1))
  const y = (v: number) => {
    const e = escala!
    return M.t + ((e.max - v) * (altura - M.t - M.b)) / (e.max - e.min)
  }

  function pontos(vals: (number | null)[]): string {
    return vals.map((v, i) => (v === null ? null : `${x(i).toFixed(1)},${y(v).toFixed(1)}`)).filter(Boolean).join(' ')
  }

  const compacto = new Intl.NumberFormat('pt-BR', { notation: 'compact', maximumFractionDigits: 1 })
  const marcasY = $derived(escala ? [0, 0.5, 1].map((f) => escala.min + f * (escala.max - escala.min)) : [])
  const passoX = $derived(Math.max(1, Math.ceil(n / 12)))
</script>

<svg viewBox="0 0 {L} {altura}" role="img" aria-label={rotulo} style="width: 100%; height: auto; display: block">
  <rect x="0" y="0" width={L} height={altura} style="fill: var(--superficie-2); stroke: var(--borda)"></rect>
  {#if escala}
    {#each marcasY as v}
      <line x1={M.l} x2={L - M.r} y1={y(v)} y2={y(v)} style="stroke: var(--linha)"></line>
      <text x={M.l - 8} y={y(v) + 4} text-anchor="end" font-size="11" style="fill: var(--texto-3)">{compacto.format(v / 100)}</text>
    {/each}
    {#each rotulos as r, i}
      {#if i % passoX === 0 || i === n - 1}
        <text x={x(i)} y={altura - 8} text-anchor="middle" font-size="11" style="fill: var(--texto-3)">{r}</text>
      {/if}
    {/each}
    {#each series as s}
      <polyline points={pontos(s.valores)} fill="none" stroke={s.cor} stroke-width="2" stroke-dasharray={s.tracejado ? '6 4' : undefined}></polyline>
    {/each}
  {:else}
    <text x={L / 2} y={altura / 2} text-anchor="middle" font-size="13" style="fill: var(--texto-3)">Sem registros no período</text>
  {/if}
</svg>
