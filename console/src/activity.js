// What each action is called, by the API's stable name. A test keeps this list complete.
import { roles } from './texts.js'

export const kinds = {
  access: 'Entradas', account: 'Dados da conta', user: 'Usuários', sso: 'Login da empresa', assistant: 'Assistentes', key: 'Chaves de API', webhook: 'Avisos', device: 'Aparelhos', billing: 'Plano e pagamentos',
  source: 'Fontes', reconciliation: 'Conciliação', adjustment: 'Ajustes', workflow: 'Fluxos', system: 'Sistema',
}

export const actions = {
  'access.first_user': 'Criou o primeiro usuário',
  'access.signed_in': 'Entrou',
  'access.account_created': 'Criou a conta',
  'access.signed_out': 'Saiu',
  'access.password_reset': 'Definiu outra senha pelo link do e-mail',
  'access.password_changed': 'Trocou a própria senha',
  'access.second_factor_on': 'Ligou o segundo fator',
  'access.second_factor_off': 'Desligou o segundo fator',
  'account.exported': 'Baixou todos os dados da conta',
  'user.created': 'Criou o usuário',
  'user.changed': 'Mudou o usuário',
  'sso.saved': 'Configurou o login da empresa para',
  'sso.domain_verified': 'Provou o domínio',
  'sso.removed': 'Removeu o login da empresa',
  'assistant.connected': 'Ligou o assistente',
  'assistant.disconnected': 'Desligou o assistente',
  'device.added': 'Ligou o resumo do dia em',
  'device.removed': 'Desligou o resumo do dia em um aparelho',
  'key.created': 'Criou a chave de API',
  'key.revoked': 'Revogou a chave de API',
  'webhook.created': 'Criou o aviso para',
  'webhook.changed': 'Mudou o aviso para',
  'webhook.removed': 'Apagou o aviso para',
  'webhook.secret_renewed': 'Trocou o segredo do aviso para',
  'billing.trial_started': 'Começou o teste grátis',
  'billing.plan_chosen': 'Escolheu um plano',
  'billing.company_changed': 'Mudou os dados da empresa',
  'billing.license_issued': 'Baixou a licença',
  'billing.payment_claimed': 'Avisou que pagou a cobrança',
  'billing.renewal_cancelled': 'Cancelou a renovação do plano',
  'billing.payments_confirmed': 'Confirmou pagamentos pelo extrato',
  'billing.payment_settled': 'Conferiu a cobrança',
  'source.created': 'Criou a fonte',
  'source.changed': 'Mudou a fonte',
  'source.fees_changed': 'Mudou as taxas contratadas da fonte',
  'source.connected': 'Conectou a fonte',
  'source.statement_uploaded': 'Enviou um extrato para a fonte',
  'reconciliation.book_imported': 'Importou o livro',
  'reconciliation.run': 'Rodou uma conciliação',
  'reconciliation.pair_reviewed': 'Revisou um par',
  'reconciliation.finding_resolved': 'Resolveu um achado',
  'reconciliation.findings_resolved': 'Resolveu vários achados',
  'reconciliation.closed': 'Assinou um fechamento de',
  'reconciliation.rule_created': 'Criou uma regra de conciliação',
  'reconciliation.rule_changed': 'Mudou uma regra de conciliação',
  'reconciliation.rule_removed': 'Removeu uma regra de conciliação',
  'adjustment.rule_created': 'Criou uma regra de ajuste',
  'adjustment.rule_deactivated': 'Desativou uma regra de ajuste',
  'adjustment.prepared': 'Preparou um ajuste',
  'adjustment.approved': 'Aprovou um ajuste',
  'adjustment.rejected': 'Recusou um ajuste',
  'workflow.created': 'Criou um fluxo',
  'workflow.changed': 'Mudou um fluxo',
  'workflow.version_created': 'Criou uma versão de um fluxo',
  'workflow.published': 'Publicou um fluxo',
  'workflow.archived': 'Arquivou um fluxo',
  'system.hook_created': 'Criou o hook',
  'system.hook_changed': 'Mudou um hook',
  'system.hook_removed': 'Removeu um hook',
  'system.identity_removed': 'Removeu uma identidade',
  'system.identity_revealed': 'Revelou dados protegidos de uma identidade',
  'system.transactions_recovered': 'Recuperou transações paradas',
  'system.search_rebuilt': 'Refez o índice da busca',
}

const role = (value) => roles[value]?.name || value
const on = { 'user.changed': { off: 'Acesso desativado', on: 'Acesso reativado' } }
const plans = { starter: 'Starter', pro: 'Pro', enterprise: 'Enterprise', free: 'Free' }
const settled = { paid: 'Pagamento confirmado', returned: 'Dinheiro devolvido', open: 'O dinheiro não estava na conta' }
const words = {
  confirmed: 'confirmado', rejected: 'rejeitado', resolved: 'resolvido', ignored: 'ignorado', monthly: 'mensal', yearly: 'anual',
}

// Each detail as a short sentence. One without a sentence here is shown as it came.
const details = {
  role: (v) => `Papel: ${role(v)}`,
  default_role: (v) => `Quem entra pela primeira vez: ${role(v)}`,
  access: (v) => on['user.changed'][v] || v,
  name: () => 'Nome trocado',
  password: () => 'Senha trocada',
  password_off: () => 'Senha só para donos',
  second_factor: () => 'Segundo fator tirado',
  company_login: () => 'Ligação com o login da empresa desfeita',
  with: () => 'Pelo login da empresa',
  revoked_keys: (v) => `Chaves revogadas junto: ${v}`,
  sending: (v) => (v === 'on' ? 'Ligado' : 'Desligado'),
  connected_by: (v) => `Que ${v} tinha ligado`,
  scopes: (v) => `Permissões: ${v}`,
  expires: (v) => `Vence em ${v.split('-').reverse().join('/')}`,
  issuer: (v) => `Provedor: ${v}`,
  plan: (v) => `Plano ${plans[v] || v}`,
  interval: (v) => `Cobrança ${words[v] || v}`,
  amount: (v) => `R$ ${v.replace('.', ',')}`,
  payments: (v) => `Pagamentos: ${v}`,
  account: (v) => (v === 'default' ? '' : `Conta ${v}`),
  signed_as: (v) => `Assinado por ${v}`,
  decision: (v) => `Par ${words[v] || v}`,
  findings: (v) => `Achados: ${v}`,
  lines: (v) => `Linhas: ${v}`,
  imported: (v) => `Lançamentos novos: ${v}`,
  skipped: (v) => `Já conhecidos: ${v}`,
  matched: (v) => `Conciliados: ${v}`,
  unmatched: (v) => `Sem par: ${v}`,
  provider: (v) => `Provedor: ${v}`,
  source: (v) => `Fonte ${v}`,
  kind: () => '',
}

export function describe({ action, target_name: name, target_id: id, details: extra = {} }) {
  const verb = actions[action] || action
  // An identifier helps only where nothing else says which one it was.
  const which = action === 'billing.payment_settled' && name ? `de ${name}` : name || (action === 'key.revoked' ? id : '')
  const lines = Object.entries(extra).map(([key, value]) => {
    if (key === 'status') return settled[value] && action.startsWith('billing.') ? settled[value] : `Situação: ${words[value] || value}`
    return Object.hasOwn(details, key) ? details[key](value) : `${key}: ${value}`
  }).filter(Boolean)
  return { title: which ? `${verb} ${which}` : verb, lines }
}

export function actorName({ kind, name } = {}) {
  if (kind === 'person') return name
  if (kind === 'api_key') return `Chave de API ${name}`
  if (kind === 'master_key') return 'Chave mestra do servidor'
  if (kind === 'operator') return 'Equipe do Tract'
  return 'Alguém sem identificação'
}

// A day in the form becomes the instant it begins where the person is. "To" includes its day.
export function range(from, to) {
  const at = (day, plus = 0) => {
    if (!day) return ''
    const [y, m, d] = day.split('-').map(Number)
    return new Date(y, m - 1, d + plus).toISOString()
  }
  return { from: at(from), to: at(to, 1) }
}
