import { useEffect, useState } from 'react'
import { activity } from '../api.js'
import { actorName, describe, kinds, range } from '../activity.js'
import { moment } from '../format.js'
import { useSession } from '../session.jsx'
import { useAction } from '../ui/hooks.js'
import { Button, Denied, Empty, Failure, Field, LinkButton, Loading, Page, Section } from '../ui/parts.jsx'

export function Activity() {
  const { isOwner } = useSession()
  if (!isOwner) return <Page title="Atividade"><Denied what="Só donos da conta veem o que cada pessoa fez." /></Page>
  return <Log />
}

function Log() {
  const [filter, setFilter] = useState({ kind: '', from: '', to: '' })
  const set = (key) => (e) => setFilter({ ...filter, [key]: e.target.value })
  const params = { kind: filter.kind, ...range(filter.from, filter.to) }
  return (
    <Page
      title="Atividade" lead="Quem fez o quê nesta conta, e quando. Nada aqui pode ser mudado ou apagado pelo Tract."
      action={<LinkButton href={activity.csv(params)} download>Baixar planilha</LinkButton>}
    >
      <Section>
        <form className="filters" onSubmit={(e) => e.preventDefault()}>
          <Field label="Mostrar">
            <select value={filter.kind} onChange={set('kind')}>
              <option value="">Tudo</option>
              {Object.entries(kinds).map(([key, name]) => <option key={key} value={key}>{name}</option>)}
            </select>
          </Field>
          <Field label="De"><input type="date" max={filter.to || undefined} value={filter.from} onChange={set('from')} /></Field>
          <Field label="Até"><input type="date" min={filter.from || undefined} value={filter.to} onChange={set('to')} /></Field>
        </form>
        {/* Another filter is another list, so an answer to the old one is dropped. */}
        <Events key={JSON.stringify(params)} params={params} />
      </Section>
    </Page>
  )
}

function Events({ params }) {
  const [events, setEvents] = useState(null)
  const [more, setMore] = useState(false)
  const load = useAction(async (seen) => {
    const page = await activity.list({ ...params, before: seen.at(-1)?.event_id })
    setEvents([...seen, ...page.events])
    setMore(page.more)
  })
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => { load.run([]) }, [])
  const filtered = Object.values(params).some(Boolean)
  return (
    <>
      {events === null && !load.error && <Loading label="Carregando a atividade" rows={6} />}
      {events?.length === 0 && (
        <Empty title={filtered ? 'Nada com esses filtros' : 'Nada registrado ainda'}>
          {filtered ? 'Escolha outro período ou mostre tudo.' : 'As próximas ações da conta aparecem aqui.'}
        </Empty>
      )}
      {events?.length > 0 && <ol className="rows">{events.map((e) => <Entry key={e.event_id} event={e} />)}</ol>}
      <Failure error={load.error} onRetry={() => load.run(events || [])} />
      {more && !load.error && <div><Button busy={load.busy} busyLabel="Carregando…" onClick={() => load.run(events)}>Ver mais antigas</Button></div>}
    </>
  )
}

function Entry({ event }) {
  const { title, lines } = describe(event)
  return (
    <li className="row">
      <div>
        <span className="row-title">{title}</span>
        <span className="row-sub">{actorName(event.actor)}</span>
        {lines.length > 0 && <span className="row-sub">{lines.join('. ')}.</span>}
      </div>
      <div className="row-end">
        <p><time dateTime={event.at}>{moment(event.at)}</time>{event.client_ip && <span className="row-sub">{event.client_ip}</span>}</p>
      </div>
    </li>
  )
}
