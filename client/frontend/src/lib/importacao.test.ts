import { describe, expect, it } from 'vitest'
import { fmtDataHora } from './importacao'

describe('fmtDataHora', () => {
  it('formata data e hora no padrão brasileiro', () => {
    expect(fmtDataHora('2026-12-14T03:07:00Z')).toMatch(/^\d{2}\/12\/2026,? \d{2}:07$/)
  })
  it('devolve o texto quando não é data', () => {
    expect(fmtDataHora('x')).toBe('x')
  })
})
