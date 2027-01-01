import { useState } from 'react'
import { auth } from '../api.js'
import { useSession } from '../session.jsx'
import { roles } from '../texts.js'
import { useAction } from '../ui/hooks.js'
import { Button, Failure, Field, Page, PasswordInput, Section } from '../ui/parts.jsx'
import { passwordProblem } from './password.js'
import { SecondFactor } from './SecondFactor.jsx'

export function Account() {
  const { user, hasPassword } = useSession()
  return (
    <Page title="Minha conta" lead={user.email}>
      <Section>
        <dl className="facts">
          <div><dt>Nome</dt><dd>{user.name || 'Sem nome'}</dd></div>
          <div><dt>Papel</dt><dd>{roles[user.role]?.name}. {roles[user.role]?.can}.</dd></div>
        </dl>
      </Section>
      {hasPassword ? <ChangePassword /> : (
        <Section split title="Senha">
          <p>Você entra pelo login da empresa e não tem senha no Tract. O segundo fator também fica por conta dele.</p>
        </Section>
      )}
      {hasPassword && <SecondFactor />}
    </Page>
  )
}

function ChangePassword() {
  const { user, leave } = useSession()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [checked, setChecked] = useState(false)
  const problem = passwordProblem(next)
  const change = useAction(async () => {
    await auth.changePassword(current, next)
    leave('Senha trocada. Entre com a nova.')
  })
  return (
    <Section split title="Trocar senha" note="Encerra todas as suas sessões, inclusive esta. As chaves de API que você criou continuam valendo.">
      <form className="form" onSubmit={(e) => { e.preventDefault(); setChecked(true); if (!problem) change.run() }}>
        <input type="hidden" name="username" autoComplete="username" value={user.email} readOnly />
        <Field label="Senha atual">
          <PasswordInput required autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} />
        </Field>
        <Field label="Nova senha" hint="De 12 a 72 caracteres. Uma frase funciona bem." error={checked && problem}>
          <PasswordInput required autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} />
        </Field>
        <Failure error={change.error} />
        <Button type="submit" kind="solid" busy={change.busy} busyLabel="Trocando…">Trocar senha</Button>
      </form>
    </Section>
  )
}
