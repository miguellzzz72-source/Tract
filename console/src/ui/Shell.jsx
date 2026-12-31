import { useEffect, useMemo, useRef, useState } from 'react'
import { auth, recon } from '../api.js'
import { roles } from '../texts.js'
import { href } from '../router.js'
import { useSession } from '../session.jsx'
import { CHECK } from '../screens/Check.jsx'
import { COMPANY } from '../screens/Company.jsx'
import { LEDGER } from '../screens/Ledger.jsx'
import { SSO } from '../screens/Sso.jsx'
import { things } from '../search.js'
import { Palette } from './Palette.jsx'
import { Brand } from './Mark.jsx'
import { Button, Failure, Notice } from './parts.jsx'
import { useAction } from './hooks.js'

const daily = [
  ['inicio', 'Início'],
  [CHECK, 'Conferir'],
  ['fontes', 'Fontes', 'wide-only'],
  ['pagamentos', 'Pagamentos'],
  ['conciliacoes', 'Conciliações'],
  ['achados', 'Achados'],
  ['fechamentos', 'Fechamentos', 'wide-only'],
]
// A phone has room for five at the thumb, so there the others are in the menu.
const tucked = daily.filter(([, , only]) => only).map(([screen, label]) => [screen, label, 'narrow-only'])

function settings({ can, isOwner, deployment }) {
  return [
    can('transactions:read') && [LEDGER, 'Livro próprio'],
    can('api-keys:read') && ['chaves', 'Chaves de API'],
    isOwner && ['usuarios', 'Usuários'],
    isOwner && [SSO, 'Login da empresa'],
    isOwner && ['atividade', 'Atividade'],
    deployment.billing_enabled && can('billing:read') && ['plano', 'Plano e uso'],
    deployment.billing_enabled && can('billing:write') && [COMPANY, 'Sua empresa'],
    ['conta', 'Minha conta'],
  ].filter(Boolean)
}

function Links({ items, current }) {
  return (
    <ul>
      {items.map(([screen, label, only]) => (
        <li key={screen} className={only}>
          <a href={href(screen)} aria-current={current === screen ? 'page' : undefined}>{label}</a>
        </li>
      ))}
    </ul>
  )
}

export function Shell({ screen, children }) {
  const session = useSession()
  const [open, setOpen] = useState(false)
  const [searching, setSearching] = useState(false)
  const main = useRef(null)
  const first = useRef(true)
  const logout = useAction(async () => {
    await auth.logout()
    session.leave('Você saiu.')
  })

  // A new screen starts at its top, for the eyes and for the screen reader.
  useEffect(() => {
    setOpen(false)
    if (first.current) {
      first.current = false
      return
    }
    window.scrollTo(0, 0)
    main.current?.focus({ preventScroll: true })
  }, [screen])

  useEffect(() => {
    if (!open) return undefined
    const close = (e) => e.key === 'Escape' && setOpen(false)
    window.addEventListener('keydown', close)
    return () => window.removeEventListener('keydown', close)
  }, [open])

  useEffect(() => {
    const search = (e) => {
      if (e.key.toLowerCase() !== 'k' || !(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return
      e.preventDefault()
      setSearching((was) => !was)
    }
    window.addEventListener('keydown', search)
    window.addEventListener(SEARCH, show)
    return () => {
      window.removeEventListener('keydown', search)
      window.removeEventListener(SEARCH, show)
    }
    function show() { setSearching(true) }
  }, [])

  const { user } = session
  return (
    <div className="shell">
      <a className="skip" href="#conteudo" onClick={(e) => { e.preventDefault(); main.current?.focus() }}>Ir para o conteúdo</a>
      <header className="rail">
        <a className="rail-brand" href="#/"><Brand /></a>
        <button type="button" className="rail-search" aria-keyshortcuts="Control+K Meta+K" onClick={search}><span>Buscar ou criar</span><kbd>{/Mac/.test(navigator.platform) ? '⌘ K' : 'Ctrl K'}</kbd></button>
        <nav className="daily" aria-label="Conciliação"><Links items={daily} current={screen} /></nav>
        <button type="button" className="menu-toggle" aria-expanded={open} aria-controls="menu" onClick={() => setOpen(!open)}>
          {open ? 'Fechar' : 'Menu'}
        </button>
        <div id="menu" className={`menu${open ? ' open' : ''}`}>
          <nav aria-label="Configurações"><Links items={[...tucked, ...settings(session)]} current={screen} /></nav>
          <div className="who">
            <p className="who-name">{user.name || user.email}</p>
            <p>{roles[user.role]?.name}</p>
            <Button kind="quiet" busy={logout.busy} onClick={logout.run}>Sair</Button>
            <Failure error={logout.error} />
          </div>
        </div>
      </header>
      {searching && <Search onClose={() => setSearching(false)} />}
      <main id="conteudo" ref={main} tabIndex={-1}>
        {session.deployment.auth_disabled && (
          <Notice title="A autenticação da API está desligada">
            <p>
              Quem alcança este servidor usa a API sem senha, mesmo fora do console. Para exigir login e chaves, defina{' '}
              <code>TRACT_SERVER_SECURE=true</code> e reinicie o servidor.
            </p>
          </Notice>
        )}
        <Unconfirmed />
        {children}
      </main>
    </div>
  )
}

const SEARCH = 'tract:buscar'
export const search = () => window.dispatchEvent(new Event(SEARCH))

function Search({ onClose }) {
  const session = useSession()
  const [sources, setSources] = useState([])
  useEffect(() => {
    recon.sources().then(setSources).catch(() => {}) // The screens are found without them.
  }, [])
  const items = useMemo(() => things(session, sources), [session, sources])
  return <Palette items={items} onClose={onClose} />
}

// Unconfirmed asks a customer to open the link that was sent at sign-up.
function Unconfirmed() {
  const { user, deployment } = useSession()
  const [sent, setSent] = useState(false)
  const resend = useAction(async () => {
    await auth.resendVerification()
    setSent(true)
  })
  if (!deployment.email_enabled || user.verified_at || user.owner_id === 'default') return null
  return (
    <div className="confirm-email" role="status">
      <p><b>Confirme seu e-mail.</b> Abra o link que enviamos para {user.email}. Sem isso, não dá para criar usuários nem chaves de API.</p>
      {sent
        ? <p>Outro link está a caminho. Veja também o lixo eletrônico.</p>
        : <button type="button" className="text" disabled={resend.busy} onClick={resend.run}>{resend.busy ? 'Enviando…' : 'Enviar outro link'}</button>}
      <Failure error={resend.error} />
    </div>
  )
}

// BookWarning says that the imported book is not what statements are compared with.
export function BookWarning() {
  const { deployment } = useSession()
  if (deployment.candidate_source !== 'ledger') return null
  return (
    <Notice title="O livro importado não será usado">
      <p>
        Este servidor compara os extratos com o ledger do próprio Tract. Para comparar com o livro que você importa, defina{' '}
        <code>TRACT_RECONCILIATION_<wbr />CANDIDATE_SOURCE=erp</code> no servidor e reinicie.
      </p>
    </Notice>
  )
}
