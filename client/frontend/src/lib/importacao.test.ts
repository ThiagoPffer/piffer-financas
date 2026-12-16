import { describe, expect, it } from 'vitest'
import { aplicarRevisao, fmtDataHora, type RecImportada } from './importacao'

describe('fmtDataHora', () => {
  it('formata data e hora no padrão brasileiro', () => {
    expect(fmtDataHora('2026-12-14T03:07:00Z')).toMatch(/^\d{2}\/12\/2026,? \d{2}:07$/)
  })
  it('devolve o texto quando não é data', () => {
    expect(fmtDataHora('x')).toBe('x')
  })
})

describe('aplicarRevisao', () => {
  const criadas: RecImportada[] = [
    { id: 1, chave: 'movimentacao:salario', descricao: 'Salário', valor: 500000, dia: 1, inicio: '2026-01', meses: 12, variavel: false },
    { id: 2, chave: 'movimentacao:celesc', descricao: 'Celesc', valor: -30000, dia: 1, inicio: '2026-01', meses: 12, variavel: true },
  ]
  const desc = [
    { chave: 'movimentacao:salario', tipo: 'recorrencia', conta_id: 3 },
    { chave: 'movimentacao:avulso', tipo: 'avulso' },
  ]
  it('sem mudança', () => {
    const r = aplicarRevisao(desc, criadas, { 'movimentacao:salario': { manter: true, dia: 1 }, 'movimentacao:celesc': { manter: true, dia: 1 } })
    expect(r.mudou).toBe(false)
    expect(r.descricoes).toEqual(desc)
  })
  it('muda o dia, descarta e acrescenta a sugerida ausente', () => {
    const r = aplicarRevisao(desc, criadas, { 'movimentacao:salario': { manter: true, dia: 5 }, 'movimentacao:celesc': { manter: false, dia: 1 } })
    expect(r.mudou).toBe(true)
    expect(r.descricoes[0]).toEqual({ chave: 'movimentacao:salario', tipo: 'recorrencia', conta_id: 3, dia: 5 })
    expect(r.descricoes[1]).toEqual(desc[1])
    expect(r.descricoes[2]).toEqual({ chave: 'movimentacao:celesc', tipo: 'avulso' })
  })
})
