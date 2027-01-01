import { useEffect, useMemo, useRef, useState } from 'react'
import { auth, billing, recon } from '../api.js'
import { BUY } from '../intent.js'
import { roles } from '../texts.js'
import { href } from '../router.js'
import { useSession } from '../session.jsx'
import { things } from '../search.js'
import { Emblem, Icon, initial } from './Icon.jsx'
import { Menu } from './Menu.jsx'
import { Palette } from './Palette.jsx'
import { PlanCard } from './PlanCard.jsx'
import { Brand } from './Mark.jsx'
import { Failure, Notice } from './parts.jsx'
import { menu, thumbs } from './nav.js'
import { useAction, useLoad, useWhenPlanChanges } from './hooks.js'

const FOLDED = 'tract:menu-recolhido'
const wasFolded = () => {
  try { return localStorage.getItem(FOLDED) === '1' } catch { return false }
}

function Item({ to: [screen, label], current }) {
  return (
    <li>
      <a href={href(screen)} title={label} aria-current={current === screen ? 'page' : undefined}><Icon name={screen} /><span>{label}</span></a>
    </li>
  )
}

// useAccount is what the frame shows about the account. None of it is worth an error there.
function useAccount(screen) {
  const { can, deployment, user } = useSession()
  const shows = deployment.billing_enabled && can('billing:read') && user.owner_id !== 'default'
  const state = useLoad(async () => {
    if (!shows) return null
    const [plan, billed, company] = await Promise.all([
      billing.subscription(), billing.invoices().catch(() => null), billing.profile().catch(() => null),
    ])
    return { plan: { ...plan, billed }, name: company?.profile.company }
  }, [shows, ['inicio', 'conciliacoes', 'plano', 'empresa', BUY].includes(screen) ? screen : ''])
  useWhenPlanChanges(state.reload)
  const kept = useRef(null)
  if (state.data) kept.current = state.data
  return { plan: kept.current?.plan, name: kept.current?.name || user.name || user.email }
}

export function Shell({ screen, children }) {
  const session = useSession()
  const [open, setOpen] = useState(false)
  const [folded, setFolded] = useState(wasFolded)
  const [searching, setSearching] = useState(false)
  const main = useRef(null)
  const account = useAccount(screen)
  const logout = useAction(async () => {
    await auth.logout()
    session.leave('Você saiu.')
  })

  // A new screen starts at its top, for the eyes and for the screen reader. On a wide screen
  // it is the sheet that scrolls, so it has the focus from the start.
  useEffect(() => {
    setOpen(false)
    window.scrollTo(0, 0)
    main.current?.scrollTo(0, 0)
    main.current?.focus({ preventScroll: true })
  }, [screen])

  useEffect(() => {
    if (!open) return undefined
    const close = (e) => e.key === 'Escape' && setOpen(false)
    window.addEventListener('keydown', close)
    return () => window.removeEventListener('keydown', close)
  }, [open])

  useEffect(() => {
    const onKey = (e) => {
      if (e.key.toLowerCase() !== 'k' || !(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return
      e.preventDefault()
      setSearching((was) => !was)
    }
    const show = () => setSearching(true)
    window.addEventListener('keydown', onKey)
    window.addEventListener(SEARCH, show)
    return () => {
      window.removeEventListener('keydown', onKey)
      window.removeEventListener(SEARCH, show)
    }
  }, [])

  function fold() {
    try { localStorage.setItem(FOLDED, folded ? '0' : '1') } catch { /* It folds all the same. */ }
    setFolded(!folded)
  }

  const { user } = session
  const create = things(session).filter((t) => t.group === 'Fazer')
  const person = user.name || user.email
  const leave = (
    <>
      <button type="button" disabled={logout.busy} onClick={logout.run}><Icon name="sair" />{logout.busy ? 'Saindo…' : 'Sair'}</button>
      <Failure error={logout.error} />
    </>
  )
  return (
    <div className={`frame${folded ? ' folded' : ''}`}>
      <a className="skip" href="#conteudo" onClick={(e) => { e.preventDefault(); main.current?.focus() }}>Ir para o conteúdo</a>
      <header className="top">
        <a className="top-brand" href="#/"><Brand /></a>
        <p className="top-account"><Emblem letter={initial(account.name)} /><span>{account.name}</span></p>
        <button type="button" className="top-search" aria-keyshortcuts="Control+K Meta+K" onClick={search}>
          <Icon name="buscar" /><span>Buscar</span><kbd>{/Mac/.test(navigator.platform) ? '⌘ K' : 'Ctrl K'}</kbd>
        </button>
        {create.length > 0 && (
          <Menu className="button solid top-new" button={<><Icon name="mais" />Novo</>}>
            <ul>{create.map((t) => <li key={t.name}><a href={href(...t.to)}><Icon name={t.icon || t.to[0]} />{t.name}</a></li>)}</ul>
          </Menu>
        )}
        <Menu className="top-person" label={`Sua conta, ${person}`} button={<span aria-hidden="true">{initial(person)}</span>}>
          <div className="drop-who"><b>{person}</b><span>{user.name ? user.email : ''}</span><span>{roles[user.role]?.name}</span></div>
          <ul>
            <li><a href={href('conta')}><Icon name="conta" />Minha conta</a></li>
            <li>{leave}</li>
          </ul>
        </Menu>
        <button type="button" className="top-menu" aria-expanded={open} aria-controls="menu" onClick={() => setOpen(!open)}>
          <Icon name={open ? 'fechar' : 'menu'} /><span className="visually-hidden">{open ? 'Fechar o menu' : 'Abrir o menu'}</span>
        </button>
      </header>
      <div id="menu" className={`side-menu${open ? ' open' : ''}`}>
        <nav aria-label="Telas">
          {menu(session).map(([name, items]) => (
            <div key={name} className="side-group">
              {name && <h2>{name}</h2>}
              <ul>{items.map((to) => <Item key={to[0]} to={to} current={screen} />)}</ul>
            </div>
          ))}
        </nav>
        <PlanCard plan={account.plan} />
        <div className="side-who">
          <p>{person}</p>
          <a href={href('conta')}><Icon name="conta" />Minha conta</a>
          {leave}
        </div>
        <button type="button" className="side-fold" aria-pressed={folded} title={folded ? 'Abrir o menu' : undefined} onClick={fold}>
          <Icon name="painel" /><span>{folded ? 'Abrir o menu' : 'Recolher o menu'}</span>
        </button>
      </div>
      {searching && <Search onClose={() => setSearching(false)} />}
      <main id="conteudo" className="sheet" ref={main} tabIndex={-1}>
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
      <nav className="thumbs" aria-label="Telas mais usadas"><ul>{thumbs.map((to) => <Item key={to[0]} to={to} current={screen} />)}</ul></nav>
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
