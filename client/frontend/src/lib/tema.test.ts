import { describe, expect, it } from 'vitest'
import { temaEfetivo } from './tema'

describe('temaEfetivo', () => {
  it('segue a escolha explícita', () => {
    expect(temaEfetivo('escuro', false)).toBe('escuro')
    expect(temaEfetivo('claro', true)).toBe('claro')
  })
  it('usa o sistema quando escolhido', () => {
    expect(temaEfetivo('sistema', true)).toBe('escuro')
    expect(temaEfetivo('sistema', false)).toBe('claro')
  })
})
