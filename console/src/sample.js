// One invented day of a marketplace, enough to show every step: five orders that agree,
// one sale received with a fee taken out, one chargeback nobody booked and one booked
// sale the statement does not have.
//
// It is dated January 2020 on purpose. Matching compares by date, so these entries can
// never pair with, or show up as missing from, a real statement.

import { recon } from './api.js'

export const SAMPLE_NAME = 'Exemplo: conta de pagamentos'
export const SAMPLE_PERIOD = 'janeiro de 2020'

// The last three say which payment the line is part of, as a provider's statement would.
const line = (external_id, amount, date, reference, description, payment_id, method, movement = 'payment') =>
  ({ external_id, amount, date, reference, description, payment_id, method, movement })

const statement = [
  line('EX-TX-01', '1284.90', '2020-01-14', 'PED-4471', 'Pix pedido 4471', 'EX-PG-4471', 'pix'),
  line('EX-TX-02', '342.00', '2020-01-14', 'PED-4472', 'Pix pedido 4472', 'EX-PG-4472', 'pix'),
  line('EX-TX-03', '89.90', '2020-01-15', 'PED-4473', 'Cartão pedido 4473', 'EX-PG-4473', 'credit_card'),
  line('EX-TX-04', '2150.00', '2020-01-15', 'PED-4475', 'Pix pedido 4475', 'EX-PG-4475', 'pix'),
  line('EX-TX-05', '475.50', '2020-01-16', 'PED-4476', 'Cartão pedido 4476', 'EX-PG-4476', 'credit_card'),
  line('EX-TX-06', '618.02', '2020-01-16', 'PED-4477', 'Cartão pedido 4477 líquido', 'EX-PG-4477', 'credit_card'),
  line('EX-TX-07', '-37.80', '2020-01-16', 'TAR-4468', 'Tarifa de contestação 4468', 'EX-PG-4468', 'credit_card', 'fee'),
]

const entry = (id, amount, date, reference, description) => ({
  external_id: id, amount, occurred_at: `${date}T00:00:00Z`, reference, description,
})

const book = [
  entry('EX-LV-01', '1284.90', '2020-01-14', 'PED-4471', 'Venda pedido 4471'),
  entry('EX-LV-02', '342.00', '2020-01-14', 'PED-4472', 'Venda pedido 4472'),
  entry('EX-LV-03', '89.90', '2020-01-14', 'PED-4473', 'Venda pedido 4473'),
  entry('EX-LV-04', '2150.00', '2020-01-15', 'PED-4475', 'Venda pedido 4475'),
  entry('EX-LV-05', '475.50', '2020-01-16', 'PED-4476', 'Venda pedido 4476'),
  entry('EX-LV-06', '640.00', '2020-01-16', 'PED-4477', 'Venda pedido 4477'),
  entry('EX-LV-07', '159.90', '2020-01-15', 'PED-4474', 'Venda pedido 4474'),
]

// What has not been paid, or has not arrived.
const open = [
  { payment_id: 'EX-PG-4478', status: 'receivable', amount: '890.00', reference: 'PED-4478', description: 'Cartão pedido 4478, 2 parcelas', method: 'credit_card', created_at: '2020-01-16', due_at: '2020-02-17' },
  { payment_id: 'EX-PG-4479', status: 'pending', amount: '249.90', reference: 'PED-4479', description: 'Boleto pedido 4479', method: 'boleto', created_at: '2020-01-16', due_at: '2020-01-20' },
  { payment_id: 'EX-PG-4470', status: 'overdue', amount: '132.50', reference: 'PED-4470', description: 'Boleto pedido 4470', method: 'boleto', created_at: '2020-01-06', due_at: '2020-01-10' },
]

// The fee is 21.98, so this pass accepts differences up to 25 reais and asks for a look.
const TOLERANCE = '25.00'

// loadSample returns the run to show. Pressing it again reuses what is already there.
export async function loadSample() {
  const existing = (await recon.sources()).find((s) => s.name === SAMPLE_NAME && s.active)
  if (existing) {
    const [run] = await recon.runs({ source_id: existing.source_id, status: 'completed', limit: 1 })
    if (run) return run
  }
  const source = existing || await recon.createSource({ name: SAMPLE_NAME, kind: 'file', currency: 'BRL', precision: 100 })
  await recon.pushEntries({ currency: 'BRL', precision: 100, label: 'exemplo', entries: book })
  await recon.pushRecords(source.source_id, statement)
  await recon.setOpenPayments(source.source_id, open)
  return recon.match(source.source_id, { tolerance: TOLERANCE })
}
