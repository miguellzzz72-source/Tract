import { useEffect, useRef, useState } from 'react'
import { auth } from '../api.js'
import { go } from '../router.js'
import { useSession } from '../session.jsx'
import { useAction } from '../ui/hooks.js'
import { Button, Failure, Field, Loading, Notice, PasswordInput } from '../ui/parts.jsx'
import { passwordProblem } from './password.js'
import { Gate } from './SignIn.jsx'

// The screens' addresses. The server writes the last two in the messages it sends.
export const FORGOT = 'esqueci-a-senha'
export const NEW_PASSWORD = 'nova-senha'
export const CONFIRM = 'confirmar'

export function Forgot() {
  const [email, setEmail] = useState('')
  const [sentTo, setSentTo] = useState('')
  const ask = useAction(async () => {
    await auth.forgot(email)
    setSentTo(email)
  })
  return (
    <Gate title="Esqueci a senha">
      {sentTo ? (
        <Notice title="Veja seu e-mail">
          <p>Se {sentTo} tiver conta no Tract, um link para escolher outra senha chega em alguns minutos. Ele vale por 1 hora.</p>
        </Notice>
      ) : (
        <form className="form" onSubmit={(e) => { e.preventDefault(); ask.run() }}>
          <Field label="E-mail da conta">
            <input type="email" name="email" autoComplete="username" required autoFocus value={email} onChange={(e) => setEmail(e.target.value)} />
          </Field>
          <Failure error={ask.error} />
          <Button type="submit" kind="solid" busy={ask.busy} busyLabel="Enviando…">Enviar link</Button>
        </form>
      )}
      <p className="note"><a href="#/">Voltar para entrar</a></p>
    </Gate>
  )
}

// useToken takes the token out of the address bar and the history, where the next person
// at this computer would find it.
function useToken(token, screen) {
  const kept = useRef(token)
  if (token) kept.current = token
  useEffect(() => {
    if (token) window.history.replaceState(null, '', `#/${screen}`)
  }, [token, screen])
  return kept.current
}

export function NewPassword({ token }) {
  const { emailEnabled, leave } = useSession()
  const kept = useToken(token, NEW_PASSWORD)
  const [password, setPassword] = useState('')
  const [checked, setChecked] = useState(false)
  const problem = passwordProblem(password)
  const change = useAction(async () => {
    await auth.reset(kept, password)
    go('inicio')
    leave('Senha trocada. Entre com a nova.')
  })
  return (
    <Gate title="Nova senha">
      <form className="form" onSubmit={(e) => { e.preventDefault(); setChecked(true); if (!problem) change.run() }}>
        <Field label="Nova senha" hint="De 12 a 72 caracteres. Uma frase funciona bem." error={checked && problem}>
          <PasswordInput name="password" autoComplete="new-password" required autoFocus value={password} onChange={(e) => setPassword(e.target.value)} />
        </Field>
        <Failure error={change.error} />
        <Button type="submit" kind="solid" busy={change.busy} busyLabel="Trocando…">Trocar senha</Button>
      </form>
      <p className="note">
        {emailEnabled && change.error?.code === 'CONSOLE_LINK_INVALID'
          ? <a href={`#/${FORGOT}`}>Pedir outro link</a>
          : <a href="#/">Voltar para entrar</a>}
      </p>
    </Gate>
  )
}

export function ConfirmEmail({ token }) {
  const { status, load } = useSession()
  const kept = useToken(token, CONFIRM)
  const [done, setDone] = useState(false)
  const confirm = useAction(async () => {
    await auth.verify(kept)
    setDone(true)
  })
  const asked = useRef(false)
  useEffect(() => {
    // A link works once, and React may run this twice.
    if (asked.current) return
    asked.current = true
    confirm.run()
  }, [confirm])
  return (
    <Gate title={done ? 'E-mail confirmado' : 'Confirmar e-mail'}>
      {done && <p className="lead">Tudo certo com o seu endereço.</p>}
      {confirm.busy && <Loading label="Confirmando" rows={1} />}
      <Failure error={confirm.error} />
      {(done || confirm.error) && (
        <div><Button kind="solid" onClick={() => { go('inicio'); load() }}>{status === 'in' ? 'Ir para o painel' : 'Entrar'}</Button></div>
      )}
    </Gate>
  )
}
