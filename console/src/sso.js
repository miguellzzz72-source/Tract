// The provider an owner picks, and the address the API wants. Only the address is stored.

const google = 'https://accounts.google.com'
const microsoft = /^https:\/\/login\.microsoftonline\.com\/([^/]+)\/v2\.0\/?$/i
const directory = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i

export function providerOf(issuer = '') {
  if (issuer === google) return { provider: 'google', value: '' }
  const tenant = issuer.match(microsoft)?.[1]
  return tenant ? { provider: 'microsoft', value: tenant } : { provider: 'other', value: issuer }
}

export function issuerFor(provider, value) {
  if (provider === 'google') return google
  if (provider === 'microsoft') return `https://login.microsoftonline.com/${value.trim()}/v2.0`
  return value.trim()
}

export function issuerProblem(provider, value) {
  if (provider === 'microsoft' && !directory.test(value.trim())) return 'É um código com 36 caracteres, como 1b2c3d4e-0000-0000-0000-123456789abc.'
  if (provider === 'other' && !/^https:\/\/\S+$/i.test(value.trim()) && !/^http:\/\/(localhost|127\.0\.0\.1)(:\d+)?/.test(value.trim())) return 'O endereço começa com https://.'
  return ''
}

export const domainOf = (email = '') => email.slice(email.lastIndexOf('@') + 1).toLowerCase()

// Why somebody came back from the provider without a session, by the name the server puts
// in the address. Anything else in the address says nothing.
const reasons = {
  expirou: 'O login demorou demais ou começou em outro navegador. Tente de novo.',
  recusado: 'O login da empresa não confirmou a entrada. Tente de novo ou fale com quem cuida dele.',
  provedor: 'Não foi possível falar com o login da empresa. Tente de novo em alguns minutos.',
  email: 'O login da empresa não confirmou um e-mail do domínio dela. Entre com a sua conta de trabalho.',
  'sem-cadastro': 'O login da empresa funcionou, mas você ainda não tem cadastro no Tract. Peça a um dono da conta.',
  desativado: 'Seu usuário no Tract está desativado. Fale com um dono da conta.',
  'outra-conta': 'Este e-mail já é usado em outra conta do Tract. Entre com a senha dela.',
  'outra-pessoa': 'Este e-mail está ligado a outra pessoa no login da empresa. Um dono da conta pode desfazer isso em Usuários.',
  falhou: 'Não foi possível entrar pelo login da empresa. Tente de novo em alguns minutos.',
}

export const ssoReason = (name) => (Object.hasOwn(reasons, name || '') ? reasons[name] : '')
