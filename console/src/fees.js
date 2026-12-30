// The fee contract of a source, between the form and the format the API reads.

export const emptyLine = () => ({
  nome: '', reconhecer: '', percentual: '', fixo: '', minimo: '', prazo_dias: '', dias: 'corridos',
  vigencia_inicio: '', vigencia_fim: '', parcelas_de: '', parcelas_ate: '',
})

const list = (text) => text.split(',').map((t) => t.trim()).filter(Boolean)

// People type "1.234,56" and "0,99"; the API takes "1234.56" and "0.99".
export function decimalText(text) {
  const t = String(text).trim().replace(/\s|R\$|%/g, '')
  return t.includes(',') ? t.replace(/\./g, '').replace(',', '.') : t
}

const shown = (value) => String(value ?? '').replace('.', ',')

export function toForm(contract) {
  return {
    feeTerms: (contract?.termos_taxa || ['taxa', 'tarifa', 'fee']).join(', '),
    holidays: (contract?.feriados || []).join(', '),
    lines: contract?.meios?.length
      ? contract.meios.map((m) => ({
          ...emptyLine(), ...m,
          reconhecer: (m.reconhecer || []).join(', '),
          percentual: shown(m.percentual), fixo: shown(m.fixo), minimo: shown(m.minimo),
          prazo_dias: shown(m.prazo_dias), parcelas_de: shown(m.parcelas_de), parcelas_ate: shown(m.parcelas_ate),
          dias: m.dias || 'corridos',
        }))
      : [emptyLine()],
  }
}

export function toContract({ feeTerms, holidays, lines }) {
  const meios = lines.map((line) => {
    const out = { nome: line.nome.trim(), reconhecer: list(line.reconhecer || line.nome), percentual: decimalText(line.percentual) || '0' }
    for (const key of ['fixo', 'minimo']) if (decimalText(line[key])) out[key] = decimalText(line[key])
    for (const key of ['prazo_dias', 'parcelas_de', 'parcelas_ate']) {
      if (String(line[key]).trim() !== '') out[key] = Number(line[key])
    }
    if (out.prazo_dias !== undefined) out.dias = line.dias
    for (const key of ['vigencia_inicio', 'vigencia_fim']) if (line[key]) out[key] = line[key]
    return out
  })
  const contract = { termos_taxa: list(feeTerms), meios }
  if (list(holidays).length) contract.feriados = list(holidays)
  return contract
}

// The server's sentence about a contract is already in Portuguese.
export const contractMessage = (detail) => detail?.split('contrato: ')[1] || ''
