import { useState } from 'react'
import { account, auth } from '../api.js'
import { useSession } from '../session.jsx'
import { roles } from '../texts.js'
import { useAction } from '../ui/hooks.js'
import { Button, Failure, Field, Page, PasswordInput, Section } from '../ui/parts.jsx'
import { passwordProblem } from './password.js'
import { SecondFactor } from './SecondFactor.jsx'

export function Account() {
  const { user, hasPassword, isOwner } = useSession()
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
      {isOwner && <Takeout />}
    </Page>
  )
}

// Takeout hands the owner everything the company has here. Nobody should stay because leaving is hard.
function Takeout() {
  const [name, setName] = useState('')
  const download = useAction(async () => {
    setName('')
    const file = await account.takeout()
    const link = document.createElement('a')
    link.href = URL.createObjectURL(file.blob)
    link.download = file.name
    link.click()
    setTimeout(() => URL.revokeObjectURL(link.href), 60_000)
    setName(file.name)
  })
  return (
    <Section split title="Dados da empresa" note="Só donos da conta baixam. Fica registrado na atividade quem baixou e quando.">
      <p>
        Um arquivo ZIP com planilhas de tudo o que é da empresa: extratos, vendas, conferências, decisões, fechamentos,
        o livro e a atividade. Senhas e chaves ficam de fora.
      </p>
      <Failure error={download.error} />
      <div className="actions">
        <Button busy={download.busy} busyLabel="Preparando o arquivo…" onClick={() => download.run()}>Baixar tudo</Button>
        {name && <p role="status">{name} foi para os seus downloads.</p>}
      </div>
    </Section>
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
