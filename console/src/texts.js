// The API explains itself in English: that is its contract. This is where the console
// says the same thing in Portuguese. A sentence it does not know is shown as it came,
// so a change of wording on the server never hides the evidence.

import { entryName, withoutIds } from './entries.js'
import { day, decimal, money } from './format.js'

const span = (text) =>
  text.replace(/^(\d+)([smhd])$/, (_, n, unit) => {
    const [one, many] = { s: ['segundo', 'segundos'], m: ['minuto', 'minutos'], h: ['hora', 'horas'], d: ['dia', 'dias'] }[unit]
    return `${n} ${n === '1' ? one : many}`
  })

const signalSentences = [
  [/^amount (.+) matches exactly$/, (m) => `Valor ${decimal(m[1])} confere exatamente`],
  [/^amount differs by (.+), within the (.+) tolerance$/, (m) => `Valor difere em ${decimal(m[1])}, dentro da tolerância de ${decimal(m[2])}`],
  [/^reference "(.+)" matches$/, (m) => `Referência ${m[1]} confere`],
  [/^reference "(.+)" is contained in "(.+)"$/, (m) => `Referência ${m[1]} está contida em ${m[2]}`],
  [/^reference "(.+)" matches all (\d+) transactions$/, (m) => `Referência ${m[1]} confere nos ${m[2]} lançamentos`],
  [/^reference "(.+)" is contained in all (\d+) transactions$/, (m) => `Referência ${m[1]} está contida nos ${m[2]} lançamentos`],
  [/^0s apart$/, () => 'Mesma data'],
  [/^(.+) apart$/, (m) => `${span(m[1])} de diferença`],
  [/^shares (.+)$/, (m) => `Termos em comum: ${m[1]}`],
  [/^the only line and the only entry of this amount in these days$/, () => 'Não há outro desse valor nesses dias, de nenhum lado'],
  [/^(\d+) lines and (\d+) entries of this amount in these days, one for each$/, (m) => `São ${m[1]} desse valor nesses dias de cada lado, um para cada`],
  [/^another free candidate scored (\d+), within (\d+) point\(s\)$/, (m) => `Outro lançamento livre fez ${m[1]} pontos, a no máximo ${m[2]} deste`],
  [/^(\d+) transactions sum to (.+), matching (.+) within (.+)$/, (m) => `${m[1]} lançamentos somam ${decimal(m[2])}, contra ${decimal(m[3])}, com tolerância de ${decimal(m[4])}`],
  [/^(\d+) transactions grouped; (\d+) point\(s\) deducted.*$/, (m) => `${m[1]} lançamentos agrupados; ${m[2]} pontos a menos, porque uma soma é mais fácil de acertar por acaso`],
  [/^(\d+) transactions grouped; no penalty.*$/, (m) => `${m[1]} lançamentos agrupados, todos com a referência`],
]

const findingSentences = [
  [/^statement line (.+) of (\S+) on (\S+) has no ledger transaction inside the matching window$/,
    (m) => `A linha ${unquote(m[1])}, de ${decimal(m[2])} em ${day(m[3])}, não tem lançamento no livro.`],
  // An entry without a reference leaves the name empty.
  [/^ledger transaction (.*) of (\S+) on (\S+) has no statement line$/,
    (m, finding) => `O lançamento ${unquote(m[1]) || nameless(finding)}, de ${decimal(m[2])} em ${day(m[3])}, não aparece no extrato.`],
  [/^statement line (.+) of (\S+) matches more than one ledger transaction equally well; the matcher chose (\S+) .*$/,
    (m) => `A linha ${unquote(m[1])}, de ${decimal(m[2])}, combina igualmente bem com mais de um lançamento.`],
  [/^statement line (.+) differs from ledger (\S+) by (\S+) \(statement (\S+), ledger (\S+)\)$/,
    (m) => `A linha ${unquote(m[1])} está com ${decimal(m[4])} no extrato e ${decimal(m[5])} no livro: diferença de ${decimal(m[3])}.`],
  [/^statement line (.+) is (\S+) away from ledger (\S+)$/,
    (m) => `A linha ${unquote(m[1])} está a ${span(m[2])} do lançamento no livro.`],
]

function unquote(text) {
  return text.replace(/^"(.*)"$/, '$1')
}

const nameless = ({ ledger_entries: entries = [] }) => (entries[0] && entryName(entries[0])) || 'sem identificação'

function translate(sentences, text, subject) {
  for (const [pattern, render] of sentences) {
    const match = pattern.exec(text || '')
    if (match) return render(match, subject)
  }
  return text || ''
}

export const signalDetail = (detail) => translate(signalSentences, detail)

// A line without an identifier of its own is called by its description, and an entry of
// the book by what is written on it, even in a sentence nobody translated.
export const findingExplanation = (finding, record) => withoutIds(translate(findingSentences,
  (finding.explanation || '').replace(/^(statement line )[0-9a-f]{32}\b/, (_, start) => start + (record?.description || 'sem identificador')),
  finding), finding)

export const signalNames = {
  amount: 'Valor', reference: 'Referência', date: 'Data', description: 'Descrição', group: 'Agrupamento', only: 'Sem outro igual', ambiguity: 'Ambiguidade',
}

export const findingKinds = {
  missing_in_ledger: {
    name: 'Sem lançamento no livro',
    next: 'Lance o que falta no livro, ou confirme que a data do lançamento está fora do período comparado.',
  },
  orphan_in_ledger: {
    name: 'Lançamento sem extrato',
    next: 'Confirme se o lançamento é desta conta e deste período. Se for, o extrato está incompleto.',
  },
  ambiguous_match: {
    name: 'Mais de um lançamento possível',
    next: 'Confira o par na conciliação e confirme o lançamento certo, ou rejeite o par.',
  },
  amount_mismatch: {
    name: 'Diferença de valor',
    next: 'Se a diferença for tarifa, lance a tarifa. Se for pagamento parcial, procure o restante.',
  },
  date_mismatch: {
    name: 'Diferença de data',
    next: 'Confirme que é a mesma transação, e não duas com o mesmo valor.',
  },
}

export const severities = { high: 'Grave', medium: 'Média', low: 'Leve' }

export const pairStatuses = {
  matched: 'Conciliado', review: 'A revisar', ambiguous: 'Ambíguo', confirmed: 'Confirmado', rejected: 'Rejeitado', unmatched: 'Sem par',
}

export const roles = {
  owner: { name: 'Dono', can: 'Faz tudo, inclusive usuários e chaves de API' },
  finance: { name: 'Financeiro', can: 'Concilia, resolve achados e assina fechamentos' },
  viewer: { name: 'Leitura', can: 'Só consulta' },
}

export const kinds = {
  file: 'Extrato em arquivo', http: 'Outro sistema, por API', push: 'Envio por API',
  abacatepay: 'AbacatePay', stripe: 'Stripe', mercadopago: 'Mercado Pago', pagarme: 'Pagar.me', asaas: 'Asaas',
}

// What went wrong and what to do about it, by the API's stable code.
const errors = {
  NETWORK: 'Não foi possível falar com o servidor. Verifique se ele está no ar e tente de novo.',
  AUTH_INVALID_CREDENTIALS: 'E-mail ou senha incorretos.',
  AUTH_SESSION_EXPIRED: 'Sua sessão terminou. Entre de novo.',
  AUTH_MISSING_API_KEY: 'Entre para continuar.',
  AUTH_CSRF_INVALID: 'Esta página ficou desatualizada. Recarregue e tente de novo.',
  AUTH_INVALID_API_KEY: 'Chave mestra incorreta. Ela é o valor de TRACT_SERVER_SECRET_KEY na configuração do servidor, ou de server.secret_key no tract.json.',
  AUTH_MASTER_KEY_REQUIRED: 'Chave mestra incorreta ou não configurada. Ela é o valor de TRACT_SERVER_SECRET_KEY na configuração do servidor, ou de server.secret_key no tract.json.',
  AUTH_UNKNOWN_RESOURCE: 'Esta é uma chave de API. O primeiro acesso pede a chave mestra, server.secret_key.',
  AUTH_INSUFFICIENT_PERMISSIONS: 'Seu papel não permite isso. Peça a um dono da conta.',
  AUTH_SCOPE_ESCALATION: 'A chave não pode ter mais permissão que você, gerenciar outras chaves nem durar mais de um ano.',
  GEN_RATE_LIMITED: 'Muitas tentativas. Espere alguns minutos e tente de novo.',
  GEN_PAYLOAD_TOO_LARGE: 'O arquivo é maior do que o servidor aceita. Divida em partes menores.',
  GEN_VALIDATION_ERROR: 'O servidor recusou os dados. Confira os campos e tente de novo.',
  CONSOLE_UNAVAILABLE: 'O servidor está sem banco de dados para o login. Verifique a conexão com o PostgreSQL.',
  CONSOLE_BUSY: 'Muita gente está entrando agora. Espere alguns segundos e tente de novo.',
  CONSOLE_ALREADY_SET_UP: 'O primeiro usuário já foi criado. Entre com e-mail e senha.',
  CONSOLE_EMAIL_TAKEN: 'Já existe um usuário com este e-mail.',
  CONSOLE_USER_NOT_FOUND: 'Este usuário não existe mais. Recarregue a lista.',
  CONSOLE_LAST_OWNER: 'Este é o único dono ativo. Torne outra pessoa dona antes de mudar.',
  CONSOLE_PASSWORD_INVALID: 'A senha precisa ter de 12 a 72 caracteres. Letras com acento contam em dobro no limite de 72.',
  CONSOLE_CODE_REQUIRED: 'Digite o código do aplicativo autenticador.',
  CONSOLE_CODE_INVALID: 'Código incorreto ou já usado. Espere o próximo aparecer no aplicativo.',
  CONSOLE_SECOND_FACTOR_ON: 'O segundo fator já está ligado. Recarregue a página.',
  CONSOLE_LINK_INVALID: 'Este link venceu ou já foi usado. Peça outro.',
  CONSOLE_EMAIL_UNAVAILABLE: 'Este servidor não envia e-mail. Fale com quem o opera.',
  CONSOLE_EMAIL_UNVERIFIED: 'Confirme seu e-mail antes. O link está na sua caixa de entrada.',
  CONSOLE_SSO_NOT_FOUND: 'Nenhuma empresa usa o login corporativo com este e-mail. Entre com a senha.',
  CONSOLE_SSO_UNAVAILABLE: 'O servidor não sabe em que endereço ele está. Quem cuida dele define TRACT_CONSOLE_URL.',
  CONSOLE_SSO_REQUIRED: 'Sua empresa pede o login dela. Use “Entrar com o login da empresa”.',
  CONSOLE_SSO_PROVIDER: 'Não foi possível ler a configuração do provedor. Confira o endereço ou o ID do diretório.',
  CONSOLE_SSO_SECRET_REQUIRED: 'Para mudar o provedor ou o cliente, digite o segredo do cliente novo.',
  CONSOLE_SSO_UNTESTED: 'Antes, alguém precisa entrar uma vez pelo login da empresa.',
  CONSOLE_SSO_CHANGED: 'Outra pessoa mudou esta configuração agora. Recarregue a página.',
  CONSOLE_SSO_LAST_WAY_IN: 'Nenhum dono ativo tem senha. Crie um dono com senha antes, ou ninguém conseguiria voltar.',
  CONSOLE_DOMAIN_PENDING: 'O registro ainda não apareceu. O DNS pode levar algumas horas. Confira o nome e o valor e tente de novo mais tarde.',
  CONSOLE_DOMAIN_TAKEN: 'Outra conta do Tract já usa este domínio. Fale com quem opera o servidor.',
  WEBHOOK_NOT_FOUND: 'Este endereço não existe mais. Recarregue a lista.',
  WEBHOOK_LIMIT: 'Esta conta já tem todos os endereços que pode ter. Apague um antes.',
  WEBHOOK_UNAVAILABLE: 'Os avisos estão indisponíveis neste servidor.',
  CONSOLE_ASSISTANTS_OFF: 'Este servidor ainda não aceita assistentes. Quem cuida dele define TRACT_CONSOLE_URL.',
  CONSOLE_ASSISTANT_NOT_FOUND: 'Este assistente já foi desligado. Recarregue a página.',
  CONSOLE_ASSISTANT_UNKNOWN: 'O Tract não reconhece quem está pedindo.',
  CONSOLE_ASSISTANT_UNREACHABLE: 'Não deu para conferir quem está pedindo.',
  CONSOLE_NOTICES_OFF: 'Este servidor não manda avisos agora.',
  CONSOLE_NOTICE_REFUSED: 'O aviso não foi aceito agora. Tente de novo em alguns minutos.',
  CONSOLE_DEVICE_NOT_FOUND: 'Este aparelho já foi desligado. Recarregue a página.',
  CONSOLE_DEVICE_GONE: 'O navegador parou de aceitar avisos. Ligue de novo neste aparelho.',
  CONSOLE_EXPORT_BUSY: 'Outro arquivo está sendo preparado agora. Tente de novo em um minuto.',
  CONSOLE_DEVICE_LIMIT: 'Você já tem 10 aparelhos. Desligue um antes.',
  CONSOLE_WRONG_PASSWORD: 'A senha atual está incorreta.',
  RECON_NOT_FOUND: 'Este item não existe mais, ou não é desta conta.',
  RECON_UNAVAILABLE: 'A conciliação está indisponível neste servidor. Verifique a conexão com o banco de dados.',
  RECON_UPLOAD_FAILED: 'O arquivo não pôde ser lido. Use OFX, CSV, Excel, PDF ou JSON, com data e valor em cada linha.',
  INGEST_FAILED: 'Nada foi aproveitado deste extrato. Veja o motivo abaixo, corrija e envie de novo.',
  RECON_SOURCE_INACTIVE: 'Esta fonte está desativada. Reative-a para receber extratos.',
  RECON_ALREADY_REVIEWED: 'Outra pessoa já decidiu isto. Recarregue para ver a decisão.',
  RECON_ALREADY_CLOSED: 'Esta conciliação já foi assinada.',
  RECON_CLOSE_BLOCKED: 'Ainda há achados graves abertos. Resolva-os antes de assinar.',
  RECON_CLOSE_NEEDS_NOTE: 'Ainda sobra diferença entre o extrato e o livro. Escreva uma observação que a explique.',
  RECON_PROVIDER_REJECTED: 'O provedor recusou a credencial. Confira se ela é de produção e tem permissão de leitura.',
  RECON_PROVIDER_UNREACHABLE: 'O provedor não respondeu. Tente de novo em alguns minutos.',
  RECON_ACCOUNT_LIMIT: 'Esta conta chegou ao limite de dados. Fale com quem opera o servidor.',
  RECON_SELECTION_TOO_LARGE: 'São linhas demais para uma conciliação só. Escolha um extrato específico.',
  TXN_INSUFFICIENT_FUNDS: 'O saldo de origem não tem esse valor. Se o dinheiro vem de fora, marque essa opção.',
  TXN_DUPLICATE_REFERENCE: 'Já existe uma transação com esta referência.',
  TXN_VALIDATION_ERROR: 'O servidor recusou a transação. Confira os campos e tente de novo.',
  TXN_ALREADY_REFUNDED: 'Esta transação já foi estornada.',
  TXN_ALREADY_COMMITTED: 'Esta reserva já foi confirmada.',
  TXN_ALREADY_VOIDED: 'Esta reserva já foi cancelada.',
  TXN_NOT_INFLIGHT: 'Esta transação não está mais em reserva. Recarregue a página.',
  LGR_ACCOUNT_LIMIT: 'Esta conta chegou ao limite de saldos.',
  BILL_QUOTA_EXCEEDED: 'As linhas do plano deste mês acabaram. Mude de plano ou espere o próximo mês.',
  BILL_PLAN_LIMIT: 'O seu plano não inclui mais do que isso.',
  BILL_INVALID_REQUEST: 'O servidor recusou os dados. Confira os campos e tente de novo.',
  BILL_TRIAL_ALREADY_USED: 'O teste grátis desta conta já foi usado.',
  BILL_CHARGE_NOT_FOUND: 'Esta cobrança não está mais aberta. Recarregue a página.',
  BILL_CLAIM_WAITING: 'Há um pagamento em conferência. Mude de plano depois que ele for confirmado.',
  BILL_STATEMENT_UNREADABLE: 'Não consegui ler este extrato. Baixe de novo no banco, de preferência em OFX.',
  BILL_LINE_USED: 'Este depósito já confirmou outra cobrança.',
  BILL_NO_RECURRENCE: 'Não há renovação para cancelar. Recarregue a página.',
  BILL_PLAN_UNAVAILABLE: 'Este plano não está à venda neste servidor.',
  BILL_PROVIDER_UNAVAILABLE: 'O pagamento on-line não está configurado neste servidor.',
  BILL_LICENSE_UNAVAILABLE: 'Este servidor não emite licenças.',
}

// What a plan holds back, by the name the server gives it.
const planLimits = {
  users: (n) => `O seu plano vai até ${n === '1' ? 'uma pessoa' : `${n} pessoas`}. Desative alguém, ou assine um plano com mais.`,
  connections: (n) => `O seu plano vai até ${n === '1' ? 'um meio de pagamento conectado' : `${n} meios de pagamento conectados`}. Desative um, ou assine um plano com mais.`,
  company_login: () => 'O login da empresa vem no plano Pro.',
  license: () => 'A licença para rodar nos seus servidores vem no plano Pro.',
  transactions: (n) => `O livro desta conta chegou às ${decimal(n)} transações do plano. Assine um plano maior para continuar.`,
}

// Why the server refused a statement in PDF, by the name it gives the reason.
const pdfReasons = {
  invalid: 'O arquivo está danificado ou não é um PDF. Baixe de novo no site do banco.',
  password: 'O PDF pede senha. Abra com a senha, salve uma cópia sem ela e envie a cópia.',
  pictures: 'O PDF é uma foto ou digitalização, sem texto para ler. Baixe o extrato no site do banco.',
  too_large: 'O PDF é grande demais. Baixe um período menor.',
  no_movements: 'Não encontrei lançamentos com data e valor neste PDF. Confira se é o extrato da conta, e não uma fatura ou um comprovante.',
  no_year: 'As datas deste PDF não têm ano, e o arquivo não diz o período. Baixe de novo escolhendo as datas, ou use OFX, CSV ou Excel.',
  no_balance: 'Este PDF não mostra o saldo inicial e o final. Sem eles não dá para provar que tudo foi lido certo, e o Tract prefere não arriscar. Use OFX, CSV ou Excel.',
  unclear_line: 'Uma linha deste PDF tem um valor ou uma data que não dá para entender com certeza. Nada foi aproveitado. Use OFX, CSV ou Excel.',
  missing_page: 'Falta uma página neste PDF, ou uma delas é só uma imagem. Envie o extrato inteiro, baixado no site do banco.',
  two_accounts: 'Este PDF tem mais de uma conta. Baixe o extrato de uma conta por vez.',
  covered: 'Este PDF tem anotação, carimbo ou campo preenchido por cima das páginas. Baixe de novo o original no site do banco.',
  ledger: 'As vendas não podem vir em PDF, porque não há saldo do banco para conferir a leitura. Use CSV ou Excel.',
}

function pdfText(detail) {
  const why = /pdf (\w+):/.exec(detail)?.[1]
  const off = /pdf balance_mismatch: page (\d+), (\d{4})-(\d\d)-(\d\d): off by (-?[\d.]+)/.exec(detail)
  if (off) {
    return `Os lançamentos que li neste PDF não fecham com o saldo impresso na página ${off[1]}, em ${off[4]}/${off[3]}/${off[2]}: a diferença é de ${money(off[5].replace('-', ''))}. Para não arriscar um valor errado, nada foi aproveitado. Use OFX, CSV ou Excel.`
  }
  return pdfReasons[why]
}

export function errorText(error) {
  const pdf = ['INGEST_FAILED', 'RECON_UPLOAD_FAILED', 'RECON_INVALID_SOURCE', 'BILL_STATEMENT_UNREADABLE', 'GEN_VALIDATION'].includes(error?.code) && pdfText(error.detail)
  if (pdf) return pdf
  if (error?.code === 'BILL_QUOTA_EXCEEDED' && /^lines unpaid/.test(error.detail)) {
    return 'Há uma cobrança de linhas a mais vencida, e por isso o plano parou no limite do mês. Pague em Plano e uso para continuar.'
  }
  const limit = error?.code === 'BILL_PLAN_LIMIT' && /: (\w+): (\d+)$/.exec(error.detail)
  if (limit && planLimits[limit[1]]) return planLimits[limit[1]](limit[2])
  const residual = error?.code === 'RECON_CLOSE_NEEDS_NOTE' && /: (-?[\d.]+) is still unexplained/.exec(error.detail)
  if (residual) return `Sobram ${decimal(residual[1])} entre o extrato e o livro. Escreva uma observação que explique a diferença.`
  if (error?.code === 'RECON_UPLOAD_FAILED' && /the ledger file has debit and credit columns/.test(error.detail)) {
    return 'As colunas Débito e Crédito não dizem se o dinheiro entrou ou saiu: na contabilidade, débito na conta do banco é entrada; no extrato, é saída. Envie o livro com uma coluna de valor com sinal, negativo para saída, ou com as colunas Entrada e Saída.'
  }
  if (error?.code === 'RECON_UPLOAD_FAILED' && /the ledger file marks its amounts as debit or credit/.test(error.detail)) {
    return 'A indicação D/C (débito ou crédito) não diz se o dinheiro entrou ou saiu: na contabilidade, débito na conta do banco é entrada; no extrato, é saída. Envie o livro com uma coluna de valor com sinal, negativo para saída, e sem a indicação, ou troque D e C por Entrada ou Saída.'
  }
  return errors[error?.code] || 'O servidor não conseguiu concluir. Tente de novo; se continuar, veja o detalhe técnico abaixo.'
}

// The server's own words, for whoever runs it. Left out when they add nothing.
export function errorDetail(error) {
  if (!error?.code || error.code === 'NETWORK' || error.code.startsWith('AUTH_') || error.code.startsWith('CONSOLE_')) return ''
  return error.detail ? `${error.code}: ${error.detail}` : error.code
}
