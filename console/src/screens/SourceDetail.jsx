import { useState } from 'react'
import { ledger, recon } from '../api.js'
import { settingsOf } from '../check.js'
import { lineTitle } from '../entries.js'
import { day, moment, money, plural } from '../format.js'
import { go } from '../router.js'
import { useSession } from '../session.jsx'
import { kinds } from '../texts.js'
import { useAction, useLoad } from '../ui/hooks.js'
import { BookWarning } from '../ui/Shell.jsx'
import { PlaceField } from '../ui/Place.jsx'
import { FeeForm } from '../ui/FeeForm.jsx'
import { FileForm } from '../ui/FileForm.jsx'
import { Rejected } from '../ui/Rejected.jsx'
import { Button, Confirm, Failure, Field, Loaded, Notice, Page, Section } from '../ui/parts.jsx'
import { RunList } from './Runs.jsx'

const pullable = ['http', 'abacatepay', 'stripe', 'mercadopago', 'pagarme', 'asaas']

export function SourceDetail({ id }) {
  const { can } = useSession()
  const state = useLoad(async () => {
    const [source, ingests, runs, places] = await Promise.all([
      recon.source(id), recon.ingests({ source_id: id }), recon.runs({ source_id: id, limit: 10 }),
      can('transactions:read') ? ledger.balances().catch(() => []) : [],
    ])
    return { source, ingests, runs, places: places.filter((b) => b.currency === source.currency) }
  }, [id])
  const [arrived, setArrived] = useState(null)

  if (state.loading || state.error) return <Page title="Fonte"><Loaded state={state}>{() => null}</Loaded></Page>
  const { source, ingests, runs, places } = state.data
  const done = (ingest, records) => { setArrived({ ingest, records }); state.reload() }

  return (
    <Page title={source.name} lead={`${kinds[source.kind] || source.kind}, em ${source.currency}${source.active ? '' : '. Desativada'}`} action={<Activate source={source} onChange={state.reload} />}>
      {source.active && <Bring source={source} onArrive={done} />}
      {arrived && <Arrived {...arrived} />}
      {(places.length > 0 || source.config.balance_id) && <Against key={source.updated_at} source={source} places={places} onChange={state.reload} />}
      {ingests.some((i) => i.record_count > 0) && source.active && <Match source={source} ingests={ingests} />}
      <FeeForm source={source} />
      <Section title="Conciliações desta fonte">
        {runs.length ? <RunList runs={runs} /> : <p className="note">Nenhuma ainda.</p>}
      </Section>
      <Section title="Extratos recebidos">
        {ingests.length ? <Ingests ingests={ingests} /> : (
          <p className="note">Nenhum ainda. Assim que o primeiro chegar, ele aparece aqui com o que foi lido.</p>
        )}
      </Section>
    </Page>
  )
}

// Against is what the statement of this source is compared with.
function Against({ source, places, onChange }) {
  const { canWrite } = useSession()
  const now = source.config.balance_id || ''
  const [place, setPlace] = useState(now)
  const save = useAction(async () => {
    await recon.updateSource(source.source_id, { ...settingsOf(source), config: { ...source.config, balance_id: place } })
    onChange()
  })
  return (
    <Section split title="Comparar com">
      <form className="form" onSubmit={(e) => { e.preventDefault(); save.run() }}>
        <PlaceField places={places} value={place} onChange={setPlace} disabled={!canWrite} />
        <Failure error={save.error} />
        {place !== now && <Button type="submit" kind="solid" busy={save.busy} busyLabel="Salvando…">Salvar</Button>}
      </form>
    </Section>
  )
}

function Activate({ source, onChange }) {
  const { canWrite } = useSession()
  const change = useAction(async (active) => {
    // Header values come back masked, and a masked value means "keep the one you have".
    const { name, kind, config, currency, precision } = source
    await recon.updateSource(source.source_id, { name, kind, config, currency, precision, active })
    onChange()
  })
  if (!canWrite) return null
  return (
    <div>
      {source.active
        ? <Confirm label="Desativar" question="Parar de receber extratos desta fonte?" confirmLabel="Desativar fonte" busy={change.busy} onConfirm={() => change.run(false)} />
        : <Button busy={change.busy} onClick={() => change.run(true)}>Reativar fonte</Button>}
      <Failure error={change.error} />
    </div>
  )
}

function Bring({ source, onArrive }) {
  const { canWrite } = useSession()
  const upload = useAction(async (file, format) => {
    // The format belongs to the source, so the next file starts from the right one.
    if (format && format !== (source.config.amount_format || '')) {
      const { name, kind, config, currency, precision, active } = source
      await recon.updateSource(source.source_id, { name, kind, currency, precision, active, config: { ...config, amount_format: format } })
    }
    const ingest = await recon.upload(source.source_id, file)
    onArrive(ingest, ingest.record_count > 0 ? await recon.records(ingest.ingest_id) : [])
    return true
  })
  const pull = useAction(async () => onArrive(await recon.pull(source.source_id), []))
  if (!canWrite) return null
  if (source.kind === 'push') {
    return (
      <Section split title="Receber extrato">
        <p>O seu sistema envia as linhas para <code>POST /reconciliation/sources/{source.source_id}/records</code>, com uma chave de API.</p>
      </Section>
    )
  }
  return (
    <Section split title="Trazer extrato">
      {pullable.includes(source.kind) ? (
        <div className="actions">
          <Button kind="solid" busy={pull.busy} busyLabel="Buscando…" onClick={pull.run}>Buscar agora</Button>
          <p className="note">Com os workers do Tract ligados, a busca também roda todo dia.</p>
        </div>
      ) : (
        <FileForm
          label="Arquivo do extrato" submit="Subir extrato" busyLabel="Enviando…" busy={upload.busy} onSend={upload.run}
          savedFormat={source.config.amount_format}
          hint="OFX, CSV, Excel, PDF ou JSON. Subir o mesmo arquivo de novo não duplica nada."
        />
      )}
      <Failure error={upload.error || pull.error} />
      <Rejected ingest={(upload.error || pull.error)?.body?.ingest} open />
    </Section>
  )
}

function Arrived({ ingest, records }) {
  const fresh = ingest.record_count > 0
  return (
    <Notice title={fresh ? plural(ingest.record_count, 'linha nova recebida', 'linhas novas recebidas') : 'Nenhuma linha nova'}>
      {records.length > 0 && (
        <>
          <p>Confira se os valores saíram certos:</p>
          <ul className="preview">
            {records.slice(0, 3).map((r) => (
              <li key={r.record_id}><span>{day(r.occurred_at)}</span><span>{r.description || lineTitle(r)}</span><span>{money(r.amount, r.currency)}</span></li>
            ))}
          </ul>
        </>
      )}
      {ingest.skipped_count > 0 && <p>{plural(ingest.skipped_count, 'linha já conhecida foi mantida', 'linhas já conhecidas foram mantidas')} como estava.</p>}
      <Rejected ingest={ingest} open />
      {fresh && <p>Agora rode a conciliação abaixo.</p>}
    </Notice>
  )
}

function Match({ source, ingests }) {
  const { canWrite } = useSession()
  const usable = ingests.filter((i) => i.record_count > 0)
  const [ingest, setIngest] = useState(usable[0].ingest_id)
  const [options, setOptions] = useState({ tolerance: '', percent: '', days: '', groups: false })
  const set = (key) => (e) => setOptions({ ...options, [key]: e.target.type === 'checkbox' ? e.target.checked : e.target.value })
  const run = useAction(async () => {
    const body = { allow_groups: options.groups }
    if (ingest) body.ingest_id = ingest
    if (options.tolerance) body.tolerance = plain(options.tolerance)
    if (options.percent) body.tolerance_percent = plain(options.percent)
    if (options.days) body.window_sec = Number(options.days) * 86400
    const result = await recon.match(source.source_id, body)
    go('conciliacoes', result.run_id)
  })
  if (!canWrite) return null

  return (
    <Section split title="Conciliar">
      <BookWarning />
      <form className="form" onSubmit={(e) => { e.preventDefault(); run.run() }}>
        <Field label="Quais linhas">
          <select value={ingest} onChange={(e) => setIngest(e.target.value)}>
            {usable.map((i, n) => (
              <option key={i.ingest_id} value={i.ingest_id}>
                {n === 0 ? 'Extrato mais recente' : 'Extrato'} de {moment(i.created_at)} ({plural(i.record_count, 'linha', 'linhas')})
              </option>
            ))}
            <option value="">Todas as linhas desta fonte</option>
          </select>
        </Field>
        <details className="options">
          <summary>Diferenças aceitas</summary>
          <Field label="Diferença de valor aceita" hint="Para quando a tarifa já vem descontada. Em reais, por exemplo 2,90.">
            <input inputMode="decimal" pattern="\d+([.,]\d{1,2})?" title="Um valor como 2,90" value={options.tolerance} onChange={set('tolerance')} />
          </Field>
          <Field label="Diferença em porcentagem" hint="Somada ao valor acima, por exemplo 3,99.">
            <input inputMode="decimal" pattern="\d{1,3}([.,]\d{1,2})?" title="Uma porcentagem como 3,99" value={options.percent} onChange={set('percent')} />
          </Field>
          <Field label="Distância entre as datas, em dias" hint="Sem preencher, o Tract aceita até 45 dias.">
            <input inputMode="numeric" pattern="[1-9]\d{0,2}" title="De 1 a 999 dias" value={options.days} onChange={set('days')} />
          </Field>
          <label className="check"><input type="checkbox" checked={options.groups} onChange={set('groups')} /> Uma linha pode somar vários lançamentos</label>
        </details>
        <Failure error={run.error} />
        <Button type="submit" kind="solid" busy={run.busy} busyLabel="Comparando…">Rodar conciliação</Button>
      </form>
    </Section>
  )
}

const plain = (text) => text.trim().replace(',', '.')

const ingestStatus = { completed: 'Lido', failed: 'Falhou', running: 'Lendo', pending: 'Na fila' }

function Ingests({ ingests }) {
  return (
    <ul className="rows">
      {ingests.map((i) => (
        <li key={i.ingest_id} className="row">
          <div>
            <span className="row-title">{moment(i.created_at)}</span>
            <span className="row-sub">
              {plural(i.record_count, 'linha nova', 'linhas novas')}
              {i.skipped_count > 0 && `, ${plural(i.skipped_count, 'já conhecida', 'já conhecidas')}`}
            </span>
            <Rejected ingest={i} />
          </div>
          <p className="row-end">{ingestStatus[i.status] || i.status}</p>
        </li>
      ))}
    </ul>
  )
}
