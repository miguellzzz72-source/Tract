import { useEffect, useRef, useState } from 'react'
import { webhooks } from '../api.js'
import { moment } from '../format.js'
import { go, href } from '../router.js'
import { useSession } from '../session.jsx'
import { Copyable } from '../ui/Copyable.jsx'
import { useAction, useLoad } from '../ui/hooks.js'
import { Button, Confirm, Denied, Empty, Failure, Field, Loaded, Notice, Page, Section } from '../ui/parts.jsx'
import { eventName, events, standing, usual, what } from '../webhooks.js'

// The screen's address.
export const WEBHOOKS = 'avisos'

const GUIDE = 'https://github.com/miguellzzz72-source/Tract/blob/main/docs/webhooks.md'

export function Webhooks({ id }) {
  const { can } = useSession()
  if (!can('webhooks:read')) return <Page title="Avisos ao seu sistema"><Denied what="Só donos da conta veem e criam avisos." /></Page>
  return id ? <Detail key={id} id={id} /> : <List />
}

function List() {
  const state = useLoad(webhooks.list, [])
  const [created, setCreated] = useState(null)
  return (
    <Page title="Avisos ao seu sistema" lead="Quando algo acontece na conta, o Tract chama um endereço seu. Para programadores, são webhooks.">
      {created && <Secret webhook={created} onDone={() => setCreated(null)} />}
      <Loaded state={state} rows={3}>
        {({ webhooks: list, limit }) => (
          <>
            {list.length > 0
              ? (
                <Section title="Endereços">
                  <ul className="rows">{list.map((w) => <Row key={w.webhook_id} webhook={w} />)}</ul>
                </Section>
              )
              : !created && <Empty title="Nenhum endereço ainda">Crie um abaixo e mande um teste. O que foi enviado fica à vista por 30 dias.</Empty>}
            {list.length < limit
              ? <Create onCreate={(w) => { setCreated(w); state.reload() }} />
              : <p className="note">Uma conta tem até {limit} endereços. Apague um para criar outro.</p>}
          </>
        )}
      </Loaded>
    </Page>
  )
}

function Row({ webhook }) {
  const [tone, text] = standing(webhook)
  return (
    <li className="row-link">
      <a href={href(WEBHOOKS, webhook.webhook_id)}>
        <span className="row-title">{webhook.description || webhook.url}</span>
        <span className="row-sub">{webhook.description ? webhook.url : webhook.events.map(eventName).join(', ')}</span>
      </a>
      <span />
      <p className="row-end"><span className={tone}>{text}</span></p>
    </li>
  )
}

// Secret shows what signs the notices, this once.
function Secret({ webhook, onDone }) {
  // The button that made it is at the end of a long form, and this is at the top.
  const box = useRef(null)
  useEffect(() => box.current.scrollIntoView({ block: 'center' }), [webhook.secret])
  return (
    <div ref={box}><Notice title="Guarde o segredo agora">
      <p>Com ele o seu sistema confere que o aviso veio do Tract. Ele não aparece de novo.</p>
      <Copyable label="Segredo" value={webhook.secret} />
      <p className="note">O formato é o do padrão Standard Webhooks, que tem biblioteca em várias linguagens. <a href={GUIDE} target="_blank" rel="noreferrer">Ver como conferir</a></p>
      <div className="actions"><Button onClick={onDone}>Já guardei</Button></div>
    </Notice></div>
  )
}

const blank = { url: '', description: '', events: usual }

function Form({ initial = blank, label, busyLabel, onSave }) {
  const [form, setForm] = useState(initial)
  const set = (key) => (e) => setForm({ ...form, [key]: e.target.value })
  const save = useAction(() => onSave({ url: form.url.trim(), description: form.description, events: form.events }))
  const toggle = (event) => setForm({ ...form, events: form.events.includes(event) ? form.events.filter((e) => e !== event) : [...form.events, event] })
  return (
    <form className="form" onSubmit={(e) => { e.preventDefault(); save.run() }}>
      <Field label="Endereço" hint="Começa com https:// e pode ser chamado pela internet.">
        <input type="url" required maxLength={2000} placeholder="https://" spellCheck={false} autoCapitalize="none" value={form.url} onChange={set('url')} />
      </Field>
      <Field label="Nome" hint="Opcional, para você reconhecer.">
        <input maxLength={120} value={form.description} onChange={set('description')} />
      </Field>
      <fieldset className="wanted">
        <legend>Avisar quando</legend>
        {Object.entries(events).map(([event, [name, text]]) => (
          <label key={event} className="check">
            <input type="checkbox" checked={form.events.includes(event)} onChange={() => toggle(event)} />
            <span>{name}<small>{text}</small></span>
          </label>
        ))}
      </fieldset>
      <Failure error={save.error} />
      <Button type="submit" kind="solid" disabled={form.events.length === 0} busy={save.busy} busyLabel={busyLabel}>{label}</Button>
    </form>
  )
}

function Create({ onCreate }) {
  const [turn, setTurn] = useState(0)
  return (
    <Section split title="Novo endereço" note="Cada aviso vai assinado. Se o seu sistema não responder, o Tract tenta mais sete vezes em pouco mais de um dia.">
      <Form key={turn} label="Criar endereço" busyLabel="Criando…" onSave={async (body) => { onCreate(await webhooks.create(body)); setTurn(turn + 1) }} />
    </Section>
  )
}

function Detail({ id }) {
  const state = useLoad(() => webhooks.get(id), [id])
  const sent = useLoad(() => webhooks.deliveries(id), [id])
  return (
    <Loaded state={state} rows={5}>
      {(w) => <Standing webhook={w} sent={sent} reload={state.reload} />}
    </Loaded>
  )
}

function Standing({ webhook, sent, reload }) {
  const { webhook_id: id, active } = webhook
  const [secret, setSecret] = useState(null)
  const [saved, setSaved] = useState(false)
  const act = useAction(async (run) => { await run(); reload(); sent.reload() })
  // What is on its way arrives in seconds, so the page looks again for a while.
  const waiting = sent.data?.deliveries.some((d) => d.status === 'pending' && d.attempts === 0)
  const [looks, setLooks] = useState(0)
  useEffect(() => {
    if (!waiting || looks >= 15) return undefined
    const timer = setTimeout(() => { setLooks(looks + 1); sent.reload() }, 2000)
    return () => clearTimeout(timer)
  }, [waiting, looks, sent.reload])
  // The answer comes a moment after the test is accepted.
  const test = useAction(async () => {
    setLooks(0)
    await webhooks.test(id)
    await new Promise((done) => { setTimeout(done, 1500) })
    sent.reload()
    reload()
  })
  return (
    <Page
      title={webhook.description || 'Endereço'} lead={webhook.url}
      action={active
        ? <Button kind="solid" busy={test.busy} busyLabel="Enviando…" onClick={test.run}>Mandar um teste</Button>
        : <Button kind="solid" busy={act.busy} onClick={() => act.run(() => webhooks.update(id, { active: true }))}>Ligar de novo</Button>}
    >
      <Failure error={test.error || act.error} />
      {secret && <Secret webhook={secret} onDone={() => setSecret(null)} />}
      {webhook.gave_up_at && !active && (
        <Notice title="Este endereço foi desligado"><p>Ele ficou 5 dias sem responder. Arrume o seu lado, ligue de novo e reenvie o que ficou para trás.</p></Notice>
      )}
      <Section title="O que foi enviado" note="Guardado por 30 dias." action={<Button onClick={sent.reload}>Atualizar</Button>}>
        <Loaded state={sent} rows={3}>
          {(page) => <Deliveries webhook={webhook} first={page} onChange={() => { setLooks(0); sent.reload(); reload() }} />}
        </Loaded>
      </Section>
      <Section split title="Configuração">
        <Form key={webhook.updated_at} initial={webhook} label="Salvar" busyLabel="Salvando…" onSave={async (body) => { await webhooks.update(id, body); setSaved(true); reload() }} />
        <p role="status" className="note">{saved && 'Salvo.'}</p>
      </Section>
      <Section split title="Segurança" note="Troque o segredo se ele vazou. O antigo deixa de valer na hora.">
        <div className="actions">
          <Confirm kind="outline" label="Trocar o segredo" question="O seu sistema recusa os avisos até receber o segredo novo." confirmLabel="Trocar" busy={act.busy} onConfirm={() => act.run(async () => setSecret(await webhooks.renew(id)))} />
          {active && <Confirm kind="outline" label="Desligar" question="O que estava a caminho também para." confirmLabel="Desligar" busy={act.busy} onConfirm={() => act.run(() => webhooks.update(id, { active: false }))} />}
          <Confirm label="Apagar" question="O histórico do que foi enviado some junto." confirmLabel="Apagar" busy={act.busy} onConfirm={async () => { await webhooks.remove(id); go(WEBHOOKS) }} />
        </div>
      </Section>
    </Page>
  )
}

function Deliveries({ webhook, first, onChange }) {
  const [older, setOlder] = useState([])
  const [more, setMore] = useState(null)
  const load = useAction(async () => {
    const page = await webhooks.deliveries(webhook.webhook_id, { before: (older.at(-1) || first.deliveries.at(-1)).delivery_id })
    setOlder([...older, ...page.deliveries])
    setMore(page.more)
  })
  if (first.deliveries.length === 0) return <Empty title="Nada enviado ainda">Mande um teste para ver chegar.</Empty>
  const known = new Set(first.deliveries.map((d) => d.delivery_id))
  return (
    <>
      <ul className="rows">
        {[...first.deliveries, ...older.filter((d) => !known.has(d.delivery_id))].map((d) => <Sent key={d.delivery_id} delivery={d} canResend={webhook.active} onChange={onChange} />)}
      </ul>
      <Failure error={load.error} />
      {(more ?? first.more) && <div><Button busy={load.busy} onClick={load.run}>Mostrar mais antigos</Button></div>}
    </>
  )
}

function Sent({ delivery: d, canResend, onChange }) {
  const [body, setBody] = useState('')
  const show = useAction(async () => setBody(body ? '' : JSON.stringify((await webhooks.delivery(d.webhook_id, d.delivery_id)).payload, null, 2)))
  const resend = useAction(async () => {
    await webhooks.resend(d.webhook_id, d.delivery_id)
    await new Promise((done) => { setTimeout(done, 1500) })
    onChange()
  })
  return (
    <li className="row sent">
      <div>
        <span className="row-title">{eventName(d.event)}</span>
        <span className="row-sub">{what(d)}</span>
        <span className="row-sub">{moment(d.created_at)}{d.next_at && d.attempts > 0 && `, próxima tentativa em ${moment(d.next_at)}`}</span>
        <Failure error={show.error || resend.error} />
      </div>
      <div className="row-end">
        <Button kind="quiet" aria-expanded={Boolean(body)} busy={show.busy} onClick={show.run}>{body ? 'Esconder' : 'Ver o que foi'}</Button>
        {canResend && d.attempts > 0 && <Button kind="quiet" busy={resend.busy} busyLabel="Enviando…" onClick={resend.run}>Reenviar</Button>}
      </div>
      {body && <pre className="sent-body" tabIndex={0}>{body}</pre>}
    </li>
  )
}
