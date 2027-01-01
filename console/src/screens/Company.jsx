import { useMemo, useState } from 'react'
import { billing } from '../api.js'
import { countries, customers, phone, segments, taxId } from '../company.js'
import { useSession } from '../session.jsx'
import { useAction, useLoad } from '../ui/hooks.js'
import { Button, Denied, Failure, Field, Loaded, Page, Section } from '../ui/parts.jsx'

export const COMPANY = 'empresa'

const Options = ({ of }) => of.map(([value, label]) => <option key={value} value={value}>{label}</option>)

// CompanyForm says who the account is. Buying a plan needs it, and nothing else does.
export function CompanyForm({ profile, label, onSaved, children }) {
  const [form, setForm] = useState(() => {
    const country = profile.country || 'BR'
    return { ...profile, country, tax_id: country === 'BR' ? taxId(profile.tax_id) : profile.tax_id, phone: phone(profile.phone, country) }
  })
  const places = useMemo(countries, [])
  const brazil = form.country === 'BR'
  const change = (field, value) => setForm({ ...form, [field]: value })
  const save = useAction(async () => onSaved(await billing.saveProfile(form)))
  // The server says which one is wrong. It belongs next to the field.
  const about = save.error?.code === 'BILL_INVALID_REQUEST' ? save.error.detail || '' : ''
  const problem = {
    tax_id: /tax_id/.test(about) && (brazil ? 'Os números não conferem. Veja se falta algum.' : 'Escreva o número de registro da empresa no país dela.'),
    phone: /phone/.test(about) && (brazil ? 'Escreva o DDD e o número.' : 'Comece pelo código do país, como +351.'),
  }
  return (
    <form className="form company" onSubmit={(e) => { e.preventDefault(); save.run() }}>
      <Field label="Nome da empresa" hint="Ou o seu, se você vende como pessoa física.">
        <input name="organization" autoComplete="organization" required maxLength={120} value={form.company} onChange={(e) => change('company', e.target.value)} />
      </Field>
      <div className="pair-fields">
        <Field label="País">
          <select name="country" autoComplete="country" value={form.country} onChange={(e) => change('country', e.target.value)}><Options of={places} /></select>
        </Field>
        <Field label={brazil ? 'CNPJ ou CPF' : 'Número de registro'} error={problem.tax_id}>
          <input name="tax-id" autoComplete="off" autoCapitalize="characters" spellCheck={false} required maxLength={brazil ? 18 : 30} value={form.tax_id}
            onChange={(e) => change('tax_id', brazil ? taxId(e.target.value) : e.target.value)} />
        </Field>
      </div>
      <Field label="Telefone" error={problem.phone} hint={brazil ? 'Com DDD, para falar com você sobre a conta.' : 'Com o código do país.'}>
        <input type="tel" name="tel" autoComplete="tel" required maxLength={24} value={form.phone} onChange={(e) => change('phone', phone(e.target.value, form.country))} />
      </Field>
      <div className="pair-fields">
        <Field label="O que a empresa faz (opcional)">
          <select name="segment" value={form.segment} onChange={(e) => change('segment', e.target.value)}><Options of={segments} /></select>
        </Field>
        <Field label="Quantos clientes tem (opcional)">
          <select name="customers" value={form.customers} onChange={(e) => change('customers', e.target.value)}><Options of={customers} /></select>
        </Field>
      </div>
      {!problem.tax_id && !problem.phone && <Failure error={save.error} />}
      <div className="actions">
        <Button type="submit" kind="solid" busy={save.busy} busyLabel="Salvando…">{label}</Button>
        {children}
      </div>
    </form>
  )
}

export function Company() {
  const { can } = useSession()
  const state = useLoad(billing.profile, [])
  const [saved, setSaved] = useState(false)
  if (!can('billing:write')) return <Page title="Sua empresa"><Denied what="Só donos da conta mudam os dados da empresa." /></Page>
  return (
    <Page title="Sua empresa" lead="Aparece na cobrança do plano. Não muda nada na conferência.">
      <Loaded state={state}>
        {({ profile }) => (
          <Section split title="Dados da cobrança" note="Usamos para emitir a cobrança e para falar com você.">
            <CompanyForm profile={profile} label="Salvar" onSaved={() => setSaved(true)}>{saved && <p role="status">Salvo.</p>}</CompanyForm>
          </Section>
        )}
      </Loaded>
    </Page>
  )
}
