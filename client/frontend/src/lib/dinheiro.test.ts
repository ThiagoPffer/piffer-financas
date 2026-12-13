import { describe, expect, it } from 'vitest'
import { fmtMoeda, fmtNum, fmtVar, parseDinheiro, fmtCotacao, fmtPct } from './dinheiro'

describe('dinheiro', () => {
  it('formata', () => {
    expect(fmtNum(142300)).toBe('1.423,00')
    expect(fmtMoeda(142300)).toBe('R$ 1.423,00')
    expect(fmtMoeda(-3556)).toBe('− R$ 35,56')
    expect(fmtMoeda(502300, 'USD')).toBe('US$ 5.023,00')
    expect(fmtVar(18700)).toBe('+187,00')
    expect(fmtVar(-25100)).toBe('−251,00')
    expect(fmtVar(null)).toBe('—')
    expect(fmtCotacao(55012)).toBe('5,5012')
    expect(fmtCotacao(55000)).toBe('5,50')
    expect(fmtPct(0.0123)).toBe('+1,2%')
  })
  it('interpreta', () => {
    expect(parseDinheiro('1.610,00')).toBe(161000)
    expect(parseDinheiro('1610')).toBe(161000)
    expect(parseDinheiro('29,57')).toBe(2957)
    expect(parseDinheiro('29.57')).toBe(2957)
    expect(parseDinheiro('-12,5')).toBe(-1250)
    expect(parseDinheiro('−12,5')).toBe(-1250)
    expect(parseDinheiro('R$ 41.380,00')).toBe(4138000)
    expect(parseDinheiro('1.234.567')).toBe(123456700)
    expect(parseDinheiro('')).toBeNull()
    expect(parseDinheiro('abc')).toBeNull()
    expect(parseDinheiro('1,234')).toBeNull()
  })
})
