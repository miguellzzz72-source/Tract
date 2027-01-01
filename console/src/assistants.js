// What the console says about assistants, and the request that waits while somebody signs in.

export const guides = {
  claude: {
    name: 'Claude',
    place: 'conectores',
    plans: 'Funciona em qualquer plano do Claude. No grátis cabe um conector próprio. Nos planos Team e Enterprise, quem adiciona é um dono da organização.',
    steps: [
      'No Claude, abra Conectores e escolha Adicionar, Adicionar conector personalizado.',
      'Cole o endereço abaixo e continue. Deixe a entrada como ele sugerir.',
      'Clique em Conectar. O Tract abre e pergunta se você permite.',
    ],
    open: 'Abrir os conectores do Claude',
    url: 'https://claude.ai/customize/connectors',
  },
  chatgpt: {
    name: 'ChatGPT',
    place: 'plugins',
    plans: 'O ChatGPT só aceita um endereço próprio nos planos Business, Enterprise e Edu. Quem adiciona é um administrador do espaço de trabalho.',
    steps: [
      'No ChatGPT, abra Plugins, clique no sinal de mais e escolha Add custom MCP server.',
      'Dê o nome Tract e cole o endereço abaixo em Connection. Na autenticação, escolha OAuth.',
      'Crie e conecte. O Tract abre e pergunta se você permite.',
    ],
    open: 'Abrir os plugins do ChatGPT',
    url: 'https://chatgpt.com/plugins',
  },
}

export const example = [
  'O que não bateu este mês?',
  'Quais vendas de dezembro ainda não caíram no banco?',
  'O cartão cobrou a taxa que eu contratei?',
  'Quanto dinheiro está parado em divergências, e quais resolvo primeiro?',
]

// reads is what the assistant gets, as far as this person has it to give.
export function reads(can) {
  return [
    ['Ler extratos, conferências, divergências e pagamentos', true],
    can('balances:read') && ['Ler os saldos e lançamentos do livro próprio', true],
    ['Não muda nada, não resolve achados e não movimenta dinheiro', false],
    ['Não vê senhas, chaves nem cobranças', false],
  ].filter(Boolean)
}

export const problemOf = (code) => (code === 'CONSOLE_ASSISTANT_UNREACHABLE'
  ? 'Volte ao assistente e tente ligar de novo em alguns minutos.'
  : 'Nada foi liberado. Se você não estava ligando um assistente agora, pode fechar esta página.')

const KEY = 'tract-assistente'
const LASTS = 15 * 60 * 1000

// keep holds the request in this tab, for somebody who goes to their company's sign-in and back.
export function keep(params, storage = sessionStorage, now = Date.now()) {
  try {
    storage.setItem(KEY, JSON.stringify({ search: new URLSearchParams(params).toString(), until: now + LASTS }))
  } catch { /* A browser that keeps nothing starts over at the assistant. */ }
}

export function kept(storage = sessionStorage, now = Date.now()) {
  try {
    const { search, until } = JSON.parse(storage.getItem(KEY))
    return until > now && typeof search === 'string' ? Object.fromEntries(new URLSearchParams(search)) : null
  } catch {
    return null
  }
}

export function takeKept(storage = sessionStorage) {
  try {
    storage.removeItem(KEY)
  } catch { /* There was nothing. */ }
}
