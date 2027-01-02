// The screens of the menu, in groups, for what this person can open. An item is an address and a name.
export function menu({ can, isOwner, deployment }) {
  const sells = deployment.billing_enabled
  return [
    ['', [['inicio', 'Início'], ['resumo', 'Resumo do dia']]],
    ['Conferência', [
      ['conferir', 'Conferir'],
      ['achados', 'Achados'],
      ['conciliacoes', 'Conciliações'],
      ['fechamentos', 'Fechamentos'],
    ]],
    ['Dinheiro', [
      ['fontes', 'Fontes'],
      ['pagamentos', 'Pagamentos'],
      can('transactions:read') && ['livro', 'Livro próprio'],
    ]],
    ['Conta', [
      isOwner && ['usuarios', 'Usuários'],
      isOwner && ['login-da-empresa', 'Login da empresa'],
      ['assistentes', 'Assistentes'],
      can('api-keys:read') && ['chaves', 'Chaves de API'],
      can('webhooks:read') && ['avisos', 'Avisos ao sistema'],
      isOwner && ['atividade', 'Atividade'],
      sells && can('billing:read') && ['plano', 'Plano e uso'],
      sells && can('billing:write') && ['empresa', 'Sua empresa'],
    ]],
  ].map(([name, items]) => [name, items.filter(Boolean)]).filter(([, items]) => items.length > 0)
}

// A phone has room for five at the thumb. The others are in the menu.
export const thumbs = [
  ['inicio', 'Início'], ['conferir', 'Conferir'], ['achados', 'Achados'], ['pagamentos', 'Pagamentos'], ['conciliacoes', 'Conciliações'],
]
