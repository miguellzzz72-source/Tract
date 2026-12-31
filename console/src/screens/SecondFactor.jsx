import { useState } from 'react'
import { auth } from '../api.js'
import { localDate } from '../format.js'
import { useSession } from '../session.jsx'
import { useAction } from '../ui/hooks.js'
import { Button, Failure, Field, Notice, PasswordInput, Section } from '../ui/parts.jsx'

const note = 'Além da senha, o Tract pede um código que muda a cada 30 segundos no seu celular. Quem descobrir sua senha não entra só com ela.'

export function SecondFactor() {
  const { user } = useSession()
  const [codes, setCodes] = useState(null)
  return (
    <Section title="Segundo fator" note={note}>
      {codes && <RecoveryCodes codes={codes} onDone={() => setCodes(null)} />}
      {!codes && (user.second_factor_at ? <TurnOff since={user.second_factor_at} /> : <TurnOn onCodes={setCodes} />)}
    </Section>
  )
}

function CodeField({ value, onChange, hint }) {
  return (
    <Field label="Código" hint={hint}>
      <input name="code" autoComplete="one-time-code" autoCapitalize="none" spellCheck={false} required maxLength={24} value={value} onChange={(e) => onChange(e.target.value)} />
    </Field>
  )
}

function TurnOn({ onCodes }) {
  const { user } = useSession()
  const [password, setPassword] = useState('')
  const [factor, setFactor] = useState(null)
  const [code, setCode] = useState('')
  const begin = useAction(async () => {
    setFactor(await auth.beginFactor(password))
    setPassword('')
  })
  const enable = useAction(async () => onCodes((await auth.enableFactor(code)).recovery_codes))

  if (!factor) {
    return (
      <form className="form" onSubmit={(e) => { e.preventDefault(); begin.run() }}>
        <input type="hidden" name="username" autoComplete="username" value={user.email} readOnly />
        <Field label="Sua senha" hint="Você vai precisar de um aplicativo autenticador, como Google Authenticator, Authy ou 1Password.">
          <PasswordInput required autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
        </Field>
        <Failure error={begin.error} />
        <Button type="submit" busy={begin.busy} busyLabel="Preparando…">Ligar segundo fator</Button>
      </form>
    )
  }
  return (
    <form className="form" onSubmit={(e) => { e.preventDefault(); enable.run() }}>
      <p>No aplicativo, adicione uma conta e aponte a câmera para este código.</p>
      <QR {...factor.qr} />
      <p className="note">Sem câmera? Digite esta chave no aplicativo: <code className="factor-key">{factor.secret.match(/.{1,4}/g).join(' ')}</code></p>
      <CodeField value={code} onChange={setCode} hint="Os 6 números que aparecem no aplicativo." />
      <Failure error={enable.error} />
      <Button type="submit" kind="solid" busy={enable.busy} busyLabel="Conferindo…">Confirmar e ligar</Button>
    </form>
  )
}

// A phone needs dark on light and a quiet border of four modules, whatever the page's colours.
function QR({ size, path }) {
  return (
    <svg className="qr" viewBox={`-4 -4 ${size + 8} ${size + 8}`} role="img" aria-label="Código QR para o aplicativo autenticador" shapeRendering="crispEdges">
      <path fill="#fff" d={`M-4 -4h${size + 8}v${size + 8}h-${size + 8}z`} />
      <path fill="#000" d={path} />
    </svg>
  )
}

function RecoveryCodes({ codes, onDone }) {
  const { load } = useSession()
  const [copied, setCopied] = useState(false)
  const copy = useAction(async () => {
    await navigator.clipboard.writeText(codes.join('\n'))
    setCopied(true)
  })
  return (
    <>
      <Notice title="Segundo fator ligado. Guarde estes códigos agora">
        <p>Cada um serve para entrar uma vez, se você perder o celular. Eles não aparecem de novo.</p>
      </Notice>
      <ul className="codes">{codes.map((c) => <li key={c}><code>{c}</code></li>)}</ul>
      <Failure error={copy.error} />
      <div className="row-end">
        <Button onClick={copy.run}>{copied ? 'Copiados' : 'Copiar códigos'}</Button>
        <Button kind="solid" onClick={() => { onDone(); load() }}>Já guardei</Button>
      </div>
    </>
  )
}

function TurnOff({ since }) {
  const { user, load } = useSession()
  const [asking, setAsking] = useState(false)
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const disable = useAction(async () => {
    await auth.disableFactor(password, code)
    load()
  })
  if (!asking) {
    return (
      <>
        <p>Ligado desde {localDate(since)}.</p>
        <div><Button kind="quiet" onClick={() => setAsking(true)}>Desligar</Button></div>
      </>
    )
  }
  return (
    <form className="form" onSubmit={(e) => { e.preventDefault(); disable.run() }}>
      <input type="hidden" name="username" autoComplete="username" value={user.email} readOnly />
      <Field label="Sua senha">
        <PasswordInput required autoFocus autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
      </Field>
      <CodeField value={code} onChange={setCode} hint="Do aplicativo, ou um código de recuperação." />
      <Failure error={disable.error} />
      <Button type="submit" busy={disable.busy} busyLabel="Desligando…">Desligar segundo fator</Button>
    </form>
  )
}
