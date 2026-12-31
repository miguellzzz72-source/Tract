// The drawing beside the sign-in forms: the same two papers that open the website, with the
// same total and three errors that hide each other. website/lib/sample-proof.ts says how the
// numbers were checked.
export const TOTAL = 'R$ 2.081,50'

export const bank = [
  ['Pix pedido 2041', '184,90'],
  ['Pix pedido 2042', '96,00'],
  ['Cartão pedido 2043', '312,50'],
  ['Pix pedido 2045', '58,70'],
  ['Pix pedido 2046', '1.249,30'],
  ['Pix recebido', '210,00', true],
  ['Tarifa do banco', '−29,90', true],
  null,
]

export const sales = [
  ['Venda 2041', '184,90'],
  ['Venda 2042', '96,00'],
  ['Venda 2043', '312,50'],
  ['Venda 2045', '58,70'],
  ['Venda 2046', '1.249,30'],
  null,
  null,
  ['Venda 2044', '180,10', true],
]
