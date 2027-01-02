import { useEffect, useRef, useState } from 'react'
import { auth } from '../api.js'
import { useRoute } from '../router.js'
import { useSession } from '../session.jsx'
import { ssoReason } from '../sso.js'
import { bank, sales, TOTAL } from '../proof.js'
import { Brand } from '../ui/Mark.jsx'
import { Button, Failure, Field, Notice, PasswordInput } from '../ui/parts.jsx'
import { useAction } from '../ui/hooks.js'
import { passwordProblem } from './password.js'
import { FORGOT } from './Links.jsx'
import { SIGN_UP } from './SignUp.jsx'
import { SSO } from './Sso.jsx'

// Gate is everything before somebody is signed in.
export function Gate({ title, children }) {
  useEffect(() => {
    document.title = `${title} · Tract`
  }, [title])
  return (
    <div className="gate">
      <header><Brand /></header>
      <main>
        <h1>{title}</h1>
        {children}
      </main>
      <Bands />
    </div>
  )
}

// The product in one drawing: two papers with the same total, and the three lines that hide
// each other in it. It says nothing the page does not.
function Bands() {
  return (
    <div className="bands" aria-hidden="true">
      <Side side="bank" name="Extrato do banco" rows={bank} />
      <Side side="sales" name="Suas vendas" rows={sales} />
    </div>
  )
}

function Side({ side, name, rows }) {
  return (
    <div className={`band ${side}`}>
      <p className="band-head"><span>{name}</span><b>{TOTAL}</b></p>
      {rows.map((row, i) => (row
        ? <p key={i} className={row[2] ? 'odd' : ''} style={{ '--i': i }}><span>{row[0]}</span><b>{row[1]}</b></p>
        : <p key={i} className="gap" />))}
    </div>
  )
}

export function SignIn({ asking }) {
  const { enter, message, canSetUp, signupEnabled, emailEnabled, ssoEnabled, support, setStatus } = useSession()
  const { screen, id } = useRoute()
  const address = useRef(null)
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [asksCode, setAsksCode] = useState(false)
  const login = useAction(async () => {
    try {
      enter(await auth.login(email, password, code))
    } catch (error) {
      // The password was right, so the next step is a question and not a failure.
      if (error.code !== 'CONSOLE_CODE_REQUIRED') throw error
      setAsksCode(true)
    }
  })
  const company = useAction(async () => window.location.assign((await auth.sso(email)).url))
  // Somebody the company's provider did not let in comes back to this address.
  const refused = screen === SSO && ssoReason(id)
  // The site links to the sign-up screen, and this server may not be taking new accounts.
  const closed = screen === SIGN_UP && !signupEnabled
  const failed = company.error || login.error
  if (asksCode) {
    return (
      // Its own key, or React would keep the e-mail field and leave the cursor nowhere.
      <Gate key="code" title="Código de segurança">
        <p className="lead">Abra o aplicativo autenticador e digite o código do Tract.</p>
        <form className="form" onSubmit={(e) => { e.preventDefault(); login.run() }}>
          <Field label="Código" hint="Sem o celular? Use um dos códigos de recuperação que você guardou.">
            <input name="code" autoComplete="one-time-code" autoCapitalize="none" spellCheck={false} required autoFocus maxLength={24} value={code} onChange={(e) => setCode(e.target.value)} />
          </Field>
          <Failure error={login.error} />
          <Button type="submit" kind="solid" busy={login.busy} busyLabel="Entrando…">Entrar</Button>
        </form>
        <p className="note"><button type="button" className="text" onClick={() => { setAsksCode(false); setCode(''); setPassword(''); login.clear() }}>Entrar com outra conta</button></p>
      </Gate>
    )
  }
  return (
    <Gate title="Entrar">
      {asking && !failed && <Notice><p>Um assistente quer ler a sua conta do Tract. Entre para ver quem é e decidir.</p></Notice>}
      {message && !asking && !failed && <Notice><p>{message}</p></Notice>}
      {closed && !message && !failed && <Notice><p>O cadastro de contas novas ainda não está aberto. Se você já tem uma conta, entre abaixo.</p></Notice>}
      {refused && !failed && <Notice tone="error"><p>{refused}</p></Notice>}
      <form className="form" onSubmit={(e) => { e.preventDefault(); company.clear(); login.run() }}>
        <Field label="E-mail">
          <input ref={address} type="email" name="email" autoComplete="username" required autoFocus value={email} onChange={(e) => setEmail(e.target.value)} />
        </Field>
        <Field label="Senha">
          <PasswordInput name="password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} />
        </Field>
        <Failure error={failed} />
        <div className="ways">
          <Button type="submit" kind="solid" busy={login.busy} busyLabel="Entrando…">Entrar</Button>
          {ssoEnabled && (
            <Button busy={company.busy} busyLabel="Abrindo…" onClick={() => { login.clear(); if (address.current.reportValidity()) company.run() }}>
              Entrar com o login da empresa
            </Button>
          )}
        </div>
      </form>
      {signupEnabled && <p className="note">Ainda não tem conta? <a href={`#/${SIGN_UP}`}>Criar conta</a></p>}
      <p className="note">
        {emailEnabled
          ? <a href={`#/${FORGOT}`}>Esqueci a senha</a>
          : support
            ? <>Esqueceu a senha? Um dono da conta define outra em Usuários. Se você é o único dono, escreva para <a href={`mailto:${support}?subject=Perdi a senha do Tract`}>{support}</a>.</>
            : 'Esqueceu a senha? Um dono da conta define outra em Usuários. Se você é o único dono, quem opera o servidor redefine com a chave mestra.'}
      </p>
      {canSetUp && <p className="note"><button type="button" className="text" onClick={() => setStatus('setup')}>Primeiro acesso ao servidor</button></p>}
    </Gate>
  )
}

export function FirstAccess() {
  const { enter, setStatus } = useSession()
  const [form, setForm] = useState({ masterKey: '', name: '', email: '', password: '' })
  const [checked, setChecked] = useState(false)
  const set = (field) => (e) => setForm({ ...form, [field]: e.target.value })
  const problem = passwordProblem(form.password)
  const create = useAction(async () => {
    const { masterKey, ...user } = form
    enter(await auth.bootstrap(masterKey.trim(), user))
  })

  function submit(e) {
    e.preventDefault()
    setChecked(true)
    if (!problem) create.run()
  }

  return (
    <Gate title="Primeiro acesso">
      <p className="lead">Crie o primeiro usuário. Ele será dono da conta e poderá criar os demais.</p>
      <form className="form" onSubmit={submit}>
        <Field label="Chave mestra do servidor" hint={<>É o valor de <code>TRACT_SERVER_SECRET_KEY</code> na configuração do servidor, ou de <code>server.secret_key</code> no <code>tract.json</code>. Usada só agora, não fica guardada.</>}>
          <PasswordInput autoComplete="off" required autoFocus value={form.masterKey} onChange={set('masterKey')} />
        </Field>
        <Field label="Seu nome" hint="Assina os achados resolvidos e os fechamentos.">
          <input autoComplete="name" required maxLength={120} value={form.name} onChange={set('name')} />
        </Field>
        <Field label="E-mail">
          <input type="email" autoComplete="username" required value={form.email} onChange={set('email')} />
        </Field>
        <Field label="Senha" hint="De 12 a 72 caracteres. Uma frase funciona bem." error={checked && problem}>
          <PasswordInput autoComplete="new-password" required value={form.password} onChange={set('password')} />
        </Field>
        <Failure error={create.error} />
        <Button type="submit" kind="solid" busy={create.busy} busyLabel="Criando…">Criar usuário e entrar</Button>
      </form>
      <p className="note"><button type="button" className="text" onClick={() => setStatus('out')}>Já tenho usuário</button></p>
    </Gate>
  )
}
