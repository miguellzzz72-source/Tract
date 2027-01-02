// Everything the search box knows how to reach, and how it matches what was typed.

const plain = (text) => text.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase()

// find keeps the items that have every typed word, the ones that begin with it first.
export function find(items, typed, most = 8) {
  const words = plain(typed).split(/\s+/).filter(Boolean)
  return items
    .map((item) => {
      const name = plain(item.name)
      const all = `${name} ${plain(item.also || '')}`
      return { item, hit: words.every((w) => all.includes(w)), first: words.length > 0 && name.startsWith(words[0]) }
    })
    .filter((x) => x.hit)
    .sort((a, b) => b.first - a.first)
    .slice(0, most)
    .map((x) => x.item)
}

// things lists what this person can do and see. sources may still be on their way.
export function things({ can, canWrite, isOwner, deployment }, sources = []) {
  const sells = deployment.billing_enabled
  return [
    canWrite && { name: 'Conferir um período', also: 'comparar extrato vendas arquivo', group: 'Fazer', to: ['conferir'] },
    canWrite && { name: 'Conectar meio de pagamento', also: 'asaas mercado pago stripe pagarme abacatepay provedor', group: 'Fazer', icon: 'conectar', to: ['fontes', null, { nova: 'conexao' }] },
    canWrite && { name: 'Criar uma fonte', also: 'conta banco extrato', group: 'Fazer', to: ['fontes', null, { nova: '1' }] },
    can('api-keys:write') && { name: 'Criar chave de API', also: 'integracao token programador', group: 'Fazer', to: ['chaves'] },
    isOwner && { name: 'Convidar uma pessoa', also: 'usuario equipe funcionario', group: 'Fazer', to: ['usuarios'] },
    sells && can('billing:write') && { name: 'Mudar de plano', also: 'assinar pagar pix preco starter pro', group: 'Fazer', icon: 'plano', to: ['assinar'] },
    ...sources.map((s) => ({ name: s.name, also: 'fonte conta', group: 'Fonte', to: ['fontes', s.source_id] })),
    { name: 'Resumo do dia', also: 'aviso celular notificacao push manha', group: 'Ver', to: ['resumo'] },
    { name: 'Achados', also: 'diferencas erros casos', group: 'Ver', to: ['achados'] },
    { name: 'Conciliações', also: 'resultados relatorio', group: 'Ver', to: ['conciliacoes'] },
    { name: 'Pagamentos', also: 'pedidos vendas', group: 'Ver', to: ['pagamentos'] },
    can('transactions:read') && { name: 'Livro próprio', also: 'ledger saldo transacao estorno caixa', group: 'Ver', to: ['livro'] },
    { name: 'Fechamentos', also: 'assinar mes', group: 'Ver', to: ['fechamentos'] },
    { name: 'Fontes', also: 'contas bancos conexoes', group: 'Ver', to: ['fontes'] },
    isOwner && { name: 'Atividade', also: 'historico auditoria quem', group: 'Ver', to: ['atividade'] },
    isOwner && { name: 'Login da empresa', also: 'sso google microsoft okta', group: 'Ver', to: ['login-da-empresa'] },
    sells && can('billing:read') && { name: 'Plano e uso', also: 'cobranca linhas limite', group: 'Ver', to: ['plano'] },
    sells && can('billing:write') && { name: 'Sua empresa', also: 'cnpj cpf telefone dados', group: 'Ver', to: ['empresa'] },
    { name: 'Minha conta', also: 'senha segundo fator', group: 'Ver', to: ['conta'] },
  ].filter(Boolean)
}
