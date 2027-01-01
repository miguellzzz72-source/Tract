// What the console says about the notices to other systems. The names of the events are the
// server's; a test keeps this list complete.

export const events = {
  'reconciliation.completed': ['Conferência pronta', 'Com quantas linhas bateram e quanto dinheiro está em aberto.'],
  'reconciliation.closed': ['Período fechado', 'Alguém assinou um fechamento.'],
  'source.failed': ['Fonte parou de responder', 'O Tract não conseguiu buscar um extrato.'],
  'transaction.applied': ['Transação registrada', 'No livro próprio.'],
  'transaction.inflight': ['Dinheiro reservado', 'No livro próprio, à espera de confirmação.'],
  'transaction.void': ['Reserva cancelada', 'No livro próprio.'],
  'transaction.rejected': ['Transação recusada', 'No livro próprio, com o motivo.'],
  'transaction_batch.completed': ['Lote registrado', 'Um lote enviado para rodar em segundo plano terminou.'],
  'transaction_batch.failed': ['Lote recusado', 'Com o motivo. Se era tudo ou nada, o que tinha entrado foi desfeito.'],
}

// The ones somebody most likely wants, marked from the start.
export const usual = ['reconciliation.completed', 'source.failed']

export const eventName = (event) => (event === 'webhook.test' ? 'Teste' : events[event]?.[0] || event)

const problems = {
  redirect: 'O endereço mandou para outro lugar. Use o endereço final.',
  timeout: 'Demorou mais de 10 segundos para responder.',
  dns: 'Este endereço não existe.',
  certificate: 'O certificado do site não é válido.',
  connection: 'Não deu para conectar.',
  address: 'O endereço não pode ser chamado.',
  secret: 'O Tract não conseguiu assinar o aviso. Troque o segredo.',
  off: 'O aviso foi desligado antes de chegar.',
}

// what says how a delivery went, in one line.
export function what({ status, response, problem, attempts }) {
  if (status === 'delivered') return `Entregue, resposta ${response}`
  if (attempts === 0 && status === 'pending') return 'A caminho'
  const why = problem === 'status' ? `O seu sistema respondeu ${response}.` : problems[problem] || ''
  return [status === 'pending' ? 'Vai tentar de novo.' : 'Não chegou.', why].filter(Boolean).join(' ')
}

// standing says how an address is doing.
export function standing({ active, gave_up_at: gaveUp, failing_since: failing }) {
  if (gaveUp && !active) return ['flagged', 'Desligado depois de 5 dias sem resposta']
  if (!active) return ['', 'Desligado']
  return failing ? ['flagged', 'Não está respondendo'] : ['', 'Ligado']
}
