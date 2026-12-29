import { useEffect, useRef, useState } from 'react'
import { auth } from '../api.js'
import { roles } from '../texts.js'
import { href } from '../router.js'
import { useSession } from '../session.jsx'
import { Brand } from './Mark.jsx'
import { Button, Failure, Notice } from './parts.jsx'
import { useAction } from './hooks.js'

const daily = [
  ['inicio', 'Início'],
  ['fontes', 'Fontes'],
  ['conciliacoes', 'Conciliações'],
  ['achados', 'Achados'],
  ['fechamentos', 'Fechamentos'],
]

function settings({ can, isOwner, deployment }) {
  return [
    can('api-keys:read') && ['chaves', 'Chaves de API'],
    isOwner && ['usuarios', 'Usuários'],
    deployment.billing_enabled && can('billing:read') && ['plano', 'Plano e uso'],
    ['conta', 'Minha conta'],
  ].filter(Boolean)
}

function Links({ items, current }) {
  return (
    <ul>
      {items.map(([screen, label]) => (
        <li key={screen}>
          <a href={href(screen)} aria-current={current === screen ? 'page' : undefined}>{label}</a>
        </li>
      ))}
    </ul>
  )
}

export function Shell({ screen, children }) {
  const session = useSession()
  const [open, setOpen] = useState(false)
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

  const { user } = session
  return (
    <div className="shell">
      <a className="skip" href="#conteudo" onClick={(e) => { e.preventDefault(); main.current?.focus() }}>Ir para o conteúdo</a>
      <header className="rail">
        <a className="rail-brand" href="#/"><Brand /></a>
        <nav className="daily" aria-label="Conciliação"><Links items={daily} current={screen} /></nav>
        <button type="button" className="menu-toggle" aria-expanded={open} aria-controls="menu" onClick={() => setOpen(!open)}>
          {open ? 'Fechar' : 'Menu'}
        </button>
        <div id="menu" className={`menu${open ? ' open' : ''}`}>
          <nav aria-label="Configurações"><Links items={settings(session)} current={screen} /></nav>
          <div className="who">
            <p className="who-name">{user.name || user.email}</p>
            <p>{roles[user.role]?.name}</p>
            <Button kind="quiet" busy={logout.busy} onClick={logout.run}>Sair</Button>
            <Failure error={logout.error} />
          </div>
        </div>
      </header>
      <main id="conteudo" ref={main} tabIndex={-1}>
        {session.deployment.auth_disabled && (
          <Notice title="A autenticação da API está desligada">
            <p>
              Quem alcança este servidor usa a API sem senha, mesmo fora do console. Para exigir login e chaves, defina{' '}
              <code>TRACT_SERVER_SECURE=true</code> e reinicie o servidor.
            </p>
          </Notice>
        )}
        {children}
      </main>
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
