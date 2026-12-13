// Itens do menu lateral, na ordem do wireframe.
export type Tela = 'painel' | 'contas' | 'fluxo' | 'cartoes' | 'recorrencias' | 'importacao' | 'config'

export const telas: { id: Tela; nome: string; icone: string; fin?: string }[] = [
  { id: 'painel', nome: 'Início', icone: 'M3 11l9-7 9 7v9a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z', fin: 'FIN-0004' },
  { id: 'contas', nome: 'Contas e saldos', icone: 'M3 7h18v12H3z M3 7l2-3h12l2 3 M16 13h2', fin: 'FIN-0004' },
  { id: 'fluxo', nome: 'Fluxo mensal', icone: 'M3 20h18 M5 16l4-5 4 3 6-8', fin: 'FIN-0005' },
  { id: 'cartoes', nome: 'Cartões e faturas', icone: 'M3 6h18v12H3z M3 10h18 M7 15h4', fin: 'FIN-0006' },
  { id: 'recorrencias', nome: 'Recorrências', icone: 'M4 12a8 8 0 0 1 14-5 M18 3v4h-4 M20 12a8 8 0 0 1-14 5 M6 21v-4h4', fin: 'FIN-0007' },
  { id: 'importacao', nome: 'Importar planilha', icone: 'M12 3v12 M7 10l5 5 5-5 M4 19h16', fin: 'FIN-0008' },
  { id: 'config', nome: 'Configurações', icone: 'M4 6h16 M4 12h16 M4 18h16 M9 4v4 M15 10v4 M7 16v4' },
]

export function telaValida(t: string | undefined): t is Tela {
  return !!t && telas.some((x) => x.id === t)
}
