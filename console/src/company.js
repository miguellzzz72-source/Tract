// What the company form asks, and how it writes numbers.

export const segments = [
  ['', 'Escolha'], ['shop', 'Loja on-line ou física'], ['marketplace', 'Marketplace'], ['payments', 'Pagamentos ou fintech'],
  ['services', 'Prestação de serviços'], ['accounting', 'Contabilidade ou BPO financeiro'], ['other', 'Outro'],
]

export const customers = [
  ['', 'Escolha'], ['1-100', 'Até 100'], ['101-1000', 'De 101 a 1.000'], ['1001-10000', 'De 1.001 a 10 mil'], ['10001+', 'Mais de 10 mil'],
]

const codes = `AD AE AF AG AI AL AM AO AR AS AT AU AW AZ BA BB BD BE BF BG BH BI BJ BM BN BO BR BS BT BW BY BZ CA CD CF CG CH CI CK CL CM CN CO CR
CU CV CW CY CZ DE DJ DK DM DO DZ EC EE EG ER ES ET FI FJ FM FO FR GA GB GD GE GG GH GI GL GM GN GQ GR GT GU GW GY HK HN HR HT HU ID IE IL IM IN IQ
IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MG MH MK ML MM MN MO MR MS MT MU MV MW MX MY MZ
NA NC NE NG NI NL NO NP NR NZ OM PA PE PF PG PH PK PL PR PS PT PW PY QA RO RS RU RW SA SB SC SD SE SG SI SK SL SM SN SO SR SS ST SV SY SZ TC TD TG
TH TJ TL TM TN TO TR TT TV TW TZ UA UG US UY UZ VA VC VE VG VI VN VU WS XK YE ZA ZM ZW`.split(/\s+/)

// countries has Brazil first and then the others by name.
export function countries() {
  const names = new Intl.DisplayNames('pt-BR', { type: 'region' })
  const all = codes.map((code) => [code, names.of(code)]).sort((a, b) => a[1].localeCompare(b[1], 'pt-BR'))
  return [...all.filter(([code]) => code === 'BR'), ...all.filter(([code]) => code !== 'BR')]
}

// taxId puts the punctuation of a CPF, or of a CNPJ, on what was typed so far.
export function taxId(typed) {
  const id = typed.toUpperCase().replace(/[^0-9A-Z]/g, '').slice(0, 14)
  if (id.length <= 11 && /^\d*$/.test(id)) {
    return id.replace(/^(\d{3})(\d)/, '$1.$2').replace(/^(\d{3}\.\d{3})(\d)/, '$1.$2').replace(/^(\d{3}\.\d{3}\.\d{3})(\d)/, '$1-$2')
  }
  return id.replace(/^(\w{2})(\w)/, '$1.$2').replace(/^(\w{2}\.\w{3})(\w)/, '$1.$2')
    .replace(/^(\w{2}\.\w{3}\.\w{3})(\w)/, '$1/$2').replace(/^(\w{2}\.\w{3}\.\w{3}\/\w{4})(\w)/, '$1-$2')
}

// phone writes a Brazilian number as (81) 99999-0000. Any other stays as it was typed.
export function phone(typed, country) {
  if (country !== 'BR') return typed
  const digits = typed.replace(/^\s*\+55/, '').replace(/\D/g, '').slice(0, 11)
  if (digits.length < 3) return digits
  const middle = digits.length > 10 ? 7 : 6
  return `(${digits.slice(0, 2)}) ${digits.slice(2, middle)}${digits.length > middle ? `-${digits.slice(middle)}` : ''}`
}
