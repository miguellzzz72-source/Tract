import { useState } from 'react'
import { auth } from '../api.js'
import { remembered, BUY, fromParams } from '../intent.js'
import { go, useRoute } from '../router.js'
import { useSession } from '../session.jsx'
import { useAction } from '../ui/hooks.js'
import { Button, Failure, Field, PasswordInput } from '../ui/parts.jsx'
import { passwordProblem } from './password.js'
import { CHECK } from './Check.jsx'
import { Preview } from '../ui/Preview.jsx'
import { Gate } from './SignIn.jsx'

// The screen's address, so that the site can link to it.
export const SIGN_UP = 'criar-conta'

export function SignUp() {
  const { enter, preview, emailEnabled } = useSession()
  const { screen, params } = useRoute()
  const wanted = screen === BUY ? fromParams(params) : remembered()
  const [form, setForm] = useState({ name: '', company: '', email: '', password: '' })
  const [checked, setChecked] = useState(false)
  const set = (field) => (e) => setForm({ ...form, [field]: e.target.value })
  const problem = passwordProblem(form.password)
  const create = useAction(async () => {
    const session = await auth.signup(form)
    if (!wanted) go(CHECK)
    enter(session)
  })

  function submit(e) {
    e.preventDefault()
    setChecked(true)
    if (!problem) create.run()
  }

  return (
    <Gate title="Criar conta">
      {wanted && <p className="lead">Falta pouco para o plano {wanted.plan === 'pro' ? 'Pro' : 'Starter'}: crie a conta, e a tela de pagamento abre em seguida.</p>}
      <p className={wanted ? 'note' : 'lead'}>14 dias com tudo do plano Pro, sem cartão. Depois, a conta continua no plano grátis.</p>
      <form className="form" onSubmit={submit}>
        <Field label="Seu nome" hint="Assina os achados resolvidos e os fechamentos.">
          <input name="name" autoComplete="name" required autoFocus maxLength={120} value={form.name} onChange={set('name')} />
        </Field>
        <Field label="Empresa">
          <input name="organization" autoComplete="organization" maxLength={120} value={form.company} onChange={set('company')} />
        </Field>
        <Field label="E-mail">
          <input type="email" name="email" autoComplete="username" required value={form.email} onChange={set('email')} />
        </Field>
        <Field label="Senha" hint={`De 12 a 72 caracteres. Uma frase funciona bem.${emailEnabled ? '' : ' Guarde bem: ainda não dá para recuperar por e-mail.'}`} error={checked && problem}>
          <PasswordInput name="password" autoComplete="new-password" required value={form.password} onChange={set('password')} />
        </Field>
        {preview && <Preview />}
        <Failure error={create.error} />
        <Button type="submit" kind="solid" busy={create.busy} busyLabel="Criando…">Criar conta e entrar</Button>
      </form>
      <p className="note">Já tem conta? <a href="#/">Entrar</a></p>
    </Gate>
  )
}
