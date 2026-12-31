import { href } from '../router.js'
import { placeName } from '../ledger.js'
import { Field } from './parts.jsx'

const Places = ({ places }) => places.map((b) => <option key={b.balance_id} value={b.balance_id}>{placeName(b.balance_id, places)}</option>)

// PlaceField asks what a statement is compared with: the sales that were sent, or a balance of
// the account's own ledger.
export function PlaceField({ label = 'O extrato é comparado com', places, value, onChange, disabled }) {
  return (
    <Field label={label} hint={value ? 'O que entrou nesse saldo é entrada no banco, e o que saiu é saída.' : 'Se você registra as vendas no livro próprio, escolha o saldo que é esta conta do banco.'}>
      <select value={value} disabled={disabled} onChange={(e) => onChange(e.target.value)}>
        <option value="">A planilha de vendas enviada</option>
        <optgroup label="Livro próprio">
          <Places places={places} />
          {value && !places.some((b) => b.balance_id === value) && <option value={value}>{placeName(value)}</option>}
        </optgroup>
      </select>
    </Field>
  )
}

// PlacePaper is the dark paper when there is no file to put on it.
export function PlacePaper({ places, value, onChange }) {
  return (
    <section className="paper sales" aria-labelledby="place-title">
      <header>
        <h2 id="place-title">Seu livro próprio</h2>
        <button type="button" className="text" onClick={() => onChange('')}>Enviar planilha</button>
      </header>
      <Field label="Qual saldo é esta conta do banco" hint="O que entrou nele é entrada no banco, e o que saiu é saída.">
        <select value={value} onChange={(e) => onChange(e.target.value)}><Places places={places} /></select>
      </Field>
      <p className="hint">Só entram as transações feitas. Reserva ainda não confirmada fica de fora. <a href={href('livro', value)}>Ver os movimentos</a></p>
    </section>
  )
}
