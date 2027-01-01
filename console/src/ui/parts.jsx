import { cloneElement, useEffect, useId, useRef, useState } from 'react'
import { href, useRoute } from '../router.js'
import { errorDetail, errorText } from '../texts.js'
import { Emblem } from './Icon.jsx'

// Lists are the screens that have a page for each of their items, and so a way back.
const lists = { fontes: 'Fontes', conciliacoes: 'Conciliações', livro: 'Livro próprio', avisos: 'Avisos ao seu sistema' }

// Page is the head of a screen, with its icon, and the body under it.
export function Page({ title, lead, action, children }) {
  const { screen, id } = useRoute()
  useEffect(() => {
    document.title = `${title} · Tract`
  }, [title])
  return (
    <div className="page">
      <header className="page-head">
        <Emblem name={screen} />
        <div className="page-name">
          {id && lists[screen] && <a className="page-back" href={href(screen)}>{lists[screen]}</a>}
          <h1>{title}</h1>
          {lead && <p className="lead">{lead}</p>}
        </div>
        {action && <div className="page-action">{action}</div>}
      </header>
      <div className="page-body">{children}</div>
    </div>
  )
}

// Section is a framed panel: a head with its name and what to do there, and a body. With
// split the head is beside the body, for what is filled in and not read.
export function Section({ title, note, action, split, children }) {
  return (
    <section className={`section${split ? ' split' : ''}`}>
      {(title || note || action) && (
        <div className="section-head">
          <div>
            {title && <h2>{title}</h2>}
            {note && <p>{note}</p>}
          </div>
          {action}
        </div>
      )}
      <div className="section-body">{children}</div>
    </section>
  )
}

export function Button({ kind = 'outline', busy, busyLabel = 'Aguarde…', children, className = '', disabled, ...rest }) {
  return (
    <button type="button" className={`button ${kind} ${className}`} disabled={disabled || busy} aria-busy={busy || undefined} {...rest}>
      {busy ? busyLabel : children}
    </button>
  )
}

export const LinkButton = ({ kind = 'outline', className = '', ...rest }) => (
  <a className={`button ${kind} ${className}`} {...rest} />
)

// Field ties a label, a hint and an error to one control.
export function Field({ label, hint, error, children }) {
  const id = useId()
  const box = useRef(null)
  // The button that found the error can be far from the field that has it.
  useEffect(() => {
    if (error) box.current?.scrollIntoView({ block: 'nearest' })
  }, [Boolean(error)])
  const described = [hint && `${id}-hint`, error && `${id}-error`].filter(Boolean).join(' ')
  return (
    <div className="field" ref={box}>
      <label htmlFor={id}>{label}</label>
      {cloneElement(children, { id, 'aria-describedby': described || undefined, 'aria-invalid': error ? true : undefined })}
      {error && <p id={`${id}-error`} className="field-error">{error}</p>}
      {hint && <p id={`${id}-hint`} className="hint">{hint}</p>}
    </div>
  )
}

export function PasswordInput({ value, onChange, ...rest }) {
  const [shown, setShown] = useState(false)
  return (
    <span className="password">
      <input {...rest} type={shown ? 'text' : 'password'} value={value} onChange={onChange} spellCheck="false" autoCapitalize="off" />
      <button type="button" onClick={() => setShown(!shown)} aria-pressed={shown}>
        {shown ? 'Ocultar' : 'Mostrar'}
      </button>
    </span>
  )
}

// Notice says something that needs reading. Only a divergence uses the accent colour.
export function Notice({ tone = 'plain', title, children }) {
  return (
    <div className={`notice ${tone}`} role={tone === 'error' ? 'alert' : 'status'}>
      {title && <p className="notice-title">{title}</p>}
      {children}
    </div>
  )
}

export function Failure({ error, onRetry }) {
  const box = useRef(null)
  useEffect(() => {
    box.current?.scrollIntoView({ block: 'nearest' })
  }, [error])
  if (!error) return null
  // A plan's limit is not a fault to look into.
  const detail = error.code === 'BILL_PLAN_LIMIT' ? '' : errorDetail(error)
  return (
    <div ref={box}>
      <Notice tone="error">
        <p>{errorText(error)}</p>
        {detail && (
          <details>
            <summary>Detalhe técnico</summary>
            <p className="code" lang="en">{detail}</p>
          </details>
        )}
        {onRetry && <Button onClick={onRetry}>Tentar de novo</Button>}
        {['BILL_PLAN_LIMIT', 'BILL_QUOTA_EXCEEDED'].includes(error.code) && <LinkButton kind="solid" href="#/assinar">Ver planos</LinkButton>}
      </Notice>
    </div>
  )
}

export function Loading({ label = 'Carregando', rows = 4 }) {
  return (
    <div className="loading" role="status">
      <span className="visually-hidden">{label}…</span>
      {Array.from({ length: rows }, (_, i) => <span key={i} className="loading-row" aria-hidden="true" />)}
    </div>
  )
}

export function Empty({ title, children, action, icon }) {
  const { screen } = useRoute()
  return (
    <div className="empty">
      <Emblem name={icon || screen} />
      <h2>{title}</h2>
      <p>{children}</p>
      {action && <div className="actions">{action}</div>}
    </div>
  )
}

export function Denied({ what }) {
  return (
    <Empty title="Seu papel não abre esta tela" action={<LinkButton href="#/">Voltar ao início</LinkButton>}>
      {what} Peça a um dono da conta para mudar o seu papel, se precisar.
    </Empty>
  )
}

// Loaded shows the state of a useLoad, and its data once there is some.
export function Loaded({ state, rows, children, denied }) {
  if (state.loading) return <Loading rows={rows} />
  if (state.error?.status === 403) return <Denied what={denied || 'Ela pede mais permissão do que você tem.'} />
  if (state.error) return <Failure error={state.error} onRetry={state.retry} />
  return children(state.data)
}

// Confirm asks before something hard to undo, in the place where it was asked for.
export function Confirm({ label, question, confirmLabel, onConfirm, busy, kind = 'quiet' }) {
  const [asking, setAsking] = useState(false)
  if (!asking) return <Button kind={kind} onClick={() => setAsking(true)}>{label}</Button>
  return <Ask question={question} confirmLabel={confirmLabel} busy={busy} onCancel={() => setAsking(false)} onConfirm={async () => { await onConfirm(); setAsking(false) }} />
}

// Ask is the question alone, for when something other than a button leads to it.
export function Ask({ question, confirmLabel, onConfirm, onCancel, busy }) {
  return (
    <span className="confirm" role="group" aria-label={question}>
      <span>{question}</span>
      <Button autoFocus kind="solid" busy={busy} onClick={onConfirm}>{confirmLabel}</Button>
      <Button kind="quiet" onClick={onCancel}>Cancelar</Button>
    </span>
  )
}

export function Choice({ label, options, value, onChange }) {
  return (
    <div className="choice" role="group" aria-label={label}>
      {options.map(([key, text]) => (
        <button key={key} type="button" aria-pressed={value === key} onClick={() => onChange(key)}>{text}</button>
      ))}
    </div>
  )
}

// FilePick is a real file input: it opens with the keyboard and takes a drop.
export function FilePick({ file, onPick, accept, ...rest }) {
  const [over, setOver] = useState(false)
  return (
    <span
      className={`file${over ? ' over' : ''}`}
      onDragOver={(e) => { e.preventDefault(); setOver(true) }}
      onDragLeave={() => setOver(false)}
      onDrop={(e) => { e.preventDefault(); setOver(false); if (e.dataTransfer.files[0]) onPick(e.dataTransfer.files[0]) }}
    >
      <input {...rest} type="file" accept={accept} onChange={(e) => onPick(e.target.files[0] || null)} />
      <span aria-hidden="true">{file ? file.name : 'Escolha um arquivo ou solte aqui'}</span>
    </span>
  )
}

// A phone needs dark on light and a quiet border of four modules, whatever the page's colours.
export function QR({ size, path, label }) {
  return (
    <svg className="qr" viewBox={`-4 -4 ${size + 8} ${size + 8}`} role="img" aria-label={label} shapeRendering="crispEdges">
      <path fill="#fff" d={`M-4 -4h${size + 8}v${size + 8}h-${size + 8}z`} />
      <path fill="#000" d={path} />
    </svg>
  )
}
