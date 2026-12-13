// Ponte com o back Go (Wails). Os erros chegam como JSON de apiclient.Error.
import * as Go from '../../wailsjs/go/main/App'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import type { apiclient, main } from '../../wailsjs/go/models'

export type Me = apiclient.Me
export type CertInfo = apiclient.CertInfo
export type Status = main.Status
export type Planilha = main.Planilha

export interface ErroApi {
  status: number
  error: string
  message: string
  tentativas_restantes?: number
  bloqueado_ate?: string
}

/** Converte o erro rejeitado pelo Wails em ErroApi. */
export function erroApi(e: unknown): ErroApi {
  const txt = typeof e === 'string' ? e : e instanceof Error ? e.message : String(e)
  try {
    const o = JSON.parse(txt)
    if (o && typeof o.error === 'string') return o as ErroApi
  } catch {
    /* não é JSON */
  }
  return { status: 0, error: 'cliente', message: txt }
}

export const api = {
  status: () => Go.Status(),
  salvarServidor: (url: string, dispositivo: string) => Go.SalvarServidor(url, dispositivo),
  escolherCertificado: () => Go.EscolherCertificado(),
  importarCertificado: (caminho: string, senha: string) => Go.ImportarCertificado(caminho, senha),
  entrar: (usuario: string, senha: string, manter: boolean) => Go.Entrar(usuario, senha, manter),
  retomar: () => Go.Retomar(),
  usuarioAtual: () => Go.UsuarioAtual(),
  sair: () => Go.Sair(),
  sairDeTodas: () => Go.SairDeTodas(),
  alterarSenha: (atual: string, nova: string) => Go.AlterarSenha(atual, nova),
  salvarUltimaTela: (tela: string) => Go.SalvarUltimaTela(tela),
  /** Chamada genérica autenticada; usada pelas telas das próximas FINs. */
  async req<T>(method: string, path: string, body?: unknown): Promise<T> {
    const txt = await Go.Requisicao(method, path, body === undefined ? '' : JSON.stringify(body))
    return (txt ? JSON.parse(txt) : undefined) as T
  },
  exportarFluxoAnual: (ano: number) => Go.ExportarFluxoAnual(ano),
  escolherPlanilha: () => Go.EscolherPlanilha(),
  baixarBackup: () => Go.BaixarBackup(),
  aoExpirarSessao: (fn: () => void) => EventsOn('sessao:expirada', fn),
}
