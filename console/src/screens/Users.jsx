import { useState } from 'react'
import { sso, users } from '../api.js'
import { localDate, plural } from '../format.js'
import { useSession } from '../session.jsx'
import { domainOf } from '../sso.js'
import { roles } from '../texts.js'
import { useAction, useLoad } from '../ui/hooks.js'
import { Ask, Button, Confirm, Denied, Failure, Field, Loaded, Notice, Page, PasswordInput, Section } from '../ui/parts.jsx'
import { passwordProblem } from './password.js'

export function Users() {
  const { isOwner } = useSession()
  if (!isOwner) return <Page title="Usuários"><Denied what="Só donos da conta veem e criam usuários." /></Page>
  return <Manage />
}

function Manage() {
  const state = useLoad(users.list, [])
  // Only to know whether a new person may do without a password.
  const company = useLoad(sso.get, [])
  const domain = company.data?.connection?.domain_verified_at && company.data.connection.domain
  const [created, setCreated] = useState(null)
  return (
    <Page title="Usuários" lead="Quem entra neste console e o que cada um pode fazer.">
      <Loaded state={state} rows={3}>
        {(list) => (
          <Section>
            <ul className="rows">{list.map((u) => <Person key={u.user_id} person={u} onChange={state.reload} />)}</ul>
          </Section>
        )}
      </Loaded>
      {created && (
        <Notice title={`${created.name || created.email} já pode entrar`}>
          <p>{created.password ? 'Passe a senha por um canal seguro e peça para trocar em Minha conta.' : 'Peça para escolher “Entrar com o login da empresa” na tela de entrada.'}</p>
        </Notice>
      )}
      <Create domain={domain} onCreate={(u) => { setCreated(u); state.reload() }} />
    </Page>
  )
}

function RoleOptions() {
  return Object.entries(roles).map(([key, r]) => <option key={key} value={key}>{r.name}: {r.can.charAt(0).toLowerCase() + r.can.slice(1)}</option>)
}

function Create({ onCreate, domain }) {
  const blank = { name: '', email: '', role: 'finance', password: '' }
  const [form, setForm] = useState(blank)
  const [checked, setChecked] = useState(false)
  const set = (key) => (e) => setForm({ ...form, [key]: e.target.value })
  const byCompany = Boolean(domain) && form.password === '' && domainOf(form.email) === domain
  const problem = byCompany ? '' : passwordProblem(form.password)
  const create = useAction(async () => {
    const user = await users.create(form)
    setForm(blank)
    setChecked(false)
    onCreate({ ...user, password: form.password !== '' })
  })
  return (
    <Section split title="Novo usuário">
      <form className="form" autoComplete="off" onSubmit={(e) => { e.preventDefault(); setChecked(true); if (!problem) create.run() }}>
        <Field label="Nome" hint="Assina os achados resolvidos e os fechamentos.">
          <input required maxLength={120} autoComplete="off" value={form.name} onChange={set('name')} />
        </Field>
        <Field label="E-mail">
          <input type="email" required autoComplete="off" value={form.email} onChange={set('email')} />
        </Field>
        <Field label="Papel">
          <select value={form.role} onChange={set('role')}><RoleOptions /></select>
        </Field>
        <Field label="Senha inicial" hint={domain ? `De 12 a 72 caracteres. Para quem tem e-mail @${domain}, pode ficar em branco: a pessoa entra pelo login da empresa.` : 'De 12 a 72 caracteres.'} error={checked && problem}>
          <PasswordInput required={!byCompany} autoComplete="new-password" value={form.password} onChange={set('password')} />
        </Field>
        <Failure error={create.error} />
        <Button type="submit" kind="solid" busy={create.busy} busyLabel="Criando…">Criar usuário</Button>
      </form>
    </Section>
  )
}

function Person({ person, onChange }) {
  const { user, load } = useSession()
  const self = person.user_id === user.user_id
  const [resetting, setResetting] = useState(false)
  const [demoting, setDemoting] = useState('')
  const [outcome, setOutcome] = useState('')
  const change = useAction(async (update) => {
    const { revoked_keys: revoked = [] } = (await users.update(person.user_id, update)) || {}
    setResetting(false)
    setDemoting('')
    setOutcome([
      update.password && 'Senha trocada. As sessões abertas dessa pessoa foram encerradas.',
      update.second_factor === false && 'Segundo fator desligado.',
      update.sso_linked === false && 'Ligação desfeita. O próximo login da empresa com este e-mail vale para este usuário.',
      revoked.length > 0 && `${plural(revoked.length, 'chave de API revogada', 'chaves de API revogadas')}.`,
    ].filter(Boolean).join(' '))
    // Changing yourself changes what this very page may show.
    if (self) load()
    else onChange()
  })
  const disabled = Boolean(person.disabled_at)
  const name = person.name || person.email
  // Only owners create keys, and they lose them with the role.
  const owner = person.role === 'owner'
  const keysStop = owner ? ` As chaves de API que ${self ? 'você' : 'essa pessoa'} criou serão revogadas, e os sistemas que as usam param.` : ''

  function pickRole(role) {
    if (owner && role !== 'owner') setDemoting(role)
    else if (demoting) setDemoting('')
    else change.run({ role })
  }

  return (
    <li className="row person">
      <div>
        <span className="row-title">{name}{self && ' (você)'}</span>
        <span className="row-sub">{person.email}</span>
        {person.second_factor_at && <span className="row-sub">Com segundo fator</span>}
        {person.sso_linked && <span className="row-sub">Entra pelo login da empresa</span>}
        {disabled && <span className="row-sub">Desativado em {localDate(person.disabled_at)}</span>}
      </div>
      <div className="row-end">
        {disabled ? <Button busy={change.busy} onClick={() => change.run({ disabled: false })}>Reativar</Button> : (
          <>
            <label className="visually-hidden" htmlFor={`role-${person.user_id}`}>Papel de {name}</label>
            <select id={`role-${person.user_id}`} value={demoting || person.role} disabled={change.busy} onChange={(e) => pickRole(e.target.value)}>
              {Object.entries(roles).map(([key, r]) => <option key={key} value={key}>{r.name}</option>)}
            </select>
            {!self && <Button kind="quiet" onClick={() => setResetting(!resetting)}>Nova senha</Button>}
            {!self && person.second_factor_at && (
              <Confirm
                label="Tirar segundo fator" question={`${name} volta a entrar só com a senha. Faça isso apenas se a pessoa perdeu o celular e os códigos de recuperação.`}
                confirmLabel="Tirar" busy={change.busy} onConfirm={() => change.run({ second_factor: false })}
              />
            )}
            {person.sso_linked && (
              <Confirm
                label="Desfazer login da empresa" question={`Use se o e-mail de ${name} passou para outra conta no provedor. As sessões abertas por ele terminam agora.`}
                confirmLabel="Desfazer" busy={change.busy} onConfirm={() => change.run({ sso_linked: false })}
              />
            )}
            <Confirm label="Desativar" question={`${self ? 'Você sai' : `${name} sai`} na hora.${keysStop}`} confirmLabel="Desativar" busy={change.busy} onConfirm={() => change.run({ disabled: true })} />
          </>
        )}
      </div>
      {demoting && (
        <Ask
          question={`${self ? 'Você deixa' : `${name} deixa`} de ser dono.${keysStop}`} confirmLabel="Mudar papel" busy={change.busy}
          onConfirm={() => change.run({ role: demoting })} onCancel={() => setDemoting('')}
        />
      )}
      {resetting && <NewPassword busy={change.busy} keysStop={keysStop} onSave={(password) => change.run({ password })} />}
      {outcome && <p className="note" role="status">{outcome}</p>}
      <Failure error={change.error} />
    </li>
  )
}

function NewPassword({ onSave, busy, keysStop }) {
  const [password, setPassword] = useState('')
  const [checked, setChecked] = useState(false)
  const problem = passwordProblem(password)
  return (
    <form className="form" onSubmit={(e) => { e.preventDefault(); setChecked(true); if (!problem) onSave(password) }}>
      <Field label="Nova senha" hint={`Encerra as sessões abertas dessa pessoa.${keysStop}`} error={checked && problem}>
        <PasswordInput autoFocus required autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} />
      </Field>
      <Button type="submit" busy={busy}>Salvar senha</Button>
    </form>
  )
}
