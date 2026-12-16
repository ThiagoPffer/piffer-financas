import { describe, expect, it } from 'vitest'
import { avisoCertificado } from './dispositivos'

const agora = new Date('2027-01-10T12:00:00Z')

describe('avisoCertificado', () => {
  it('não avisa com mais de 30 dias', () => {
    expect(avisoCertificado('2027-03-01T00:00:00Z', agora)).toBeNull()
    expect(avisoCertificado(null, agora)).toBeNull()
    expect(avisoCertificado('lixo', agora)).toBeNull()
  })
  it('avisa perto do vencimento', () => {
    const a = avisoCertificado('2027-01-25T12:00:00Z', agora)
    expect(a?.vencido).toBe(false)
    expect(a?.dias).toBe(15)
    expect(a?.texto).toContain('em 15 dias')
    expect(avisoCertificado('2027-01-11T00:00:00Z', agora)?.texto).toContain('amanhã')
  })
  it('marca vencido', () => {
    expect(avisoCertificado('2027-01-09T00:00:00Z', agora)?.vencido).toBe(true)
  })
})
