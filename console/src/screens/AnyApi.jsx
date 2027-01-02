import { useState } from 'react'
import { recon } from '../api.js'
import { auths, centsExample, fields, headersOf, kindsToAsk, pagesSay, pageWays, pick, problemOf } from '../connector.js'
import { lineTitle } from '../entries.js'
import { day, money, plural } from '../format.js'
import { go, href } from '../router.js'
import { useAction } from '../ui/hooks.js'
import { Rejected } from '../ui/Rejected.jsx'
import { Button, Choice, Failure, Field, LinkButton, Notice, PasswordInput } from '../ui/parts.jsx'

const DAYS = 7

// AnyApi connects a system Tract does not know. It asks for the address and the key, shows what
// came and lets the person correct it. Nothing is stored before the last button.
export function AnyApi() {
  const [form, setForm] = useState({ url: '', auth: 'bearer', secret: '', header: '', user: '', currency: 'BRL', name: '' })
  const [days, setDays] = useState(DAYS)
  const [preview, setPreview] = useState(null)
  const [config, setConfig] = useState(null)
  const set = (key) => (e) => { setForm({ ...form, [key]: e.target.value }); if (key !== 'name') setPreview(null) }

  // The answer masks the credential, so the one typed here goes along every time.
  const full = (c, window) => ({ ...c, headers: headersOf(form), window_days: Number(window) || DAYS })
  const ask = useAction(async (next, detect, window = days) => {
    setConfig(next)
    const found = await recon.preview({ config: full(next, window), currency: form.currency, precision: 100, detect })
    setPreview(found)
    setConfig(found.config)
  })
  const start = (window = days) => { setDays(window); ask.run({ url: form.url.trim() }, true, window) }
  // Another amount may be written in another way, so that much is worked out again.
  const change = (next) => ask.run(next, !next.amount_format)
  const save = useAction(async () => {
    const source = await recon.createSource({ name: form.name.trim(), kind: 'http', currency: form.currency, precision: 100, config: full(config, days) })
    setForm({ ...form, secret: '' })
    // The source exists from here on. Its own page shows a pull that failed.
    await recon.pull(source.source_id).catch(() => {})
    go('fontes', source.source_id)
  })
  const problem = ask.error && problemOf(ask.error.message)
  const ready = preview && config?.field_map?.amount && config.field_map.date && preview.records.length > 0

  return (
    <div className="connector">
      <form className="form" onSubmit={(e) => { e.preventDefault(); start() }}>
        <Field label="Endereço que lista os pagamentos" hint="Está na documentação do sistema. Se ele tiver datas, como ?inicio=2026-12-01&fim=2026-12-31, deixe: o Tract troca pelas de cada dia.">
          <input required autoFocus type="url" maxLength={2000} placeholder="https://api.exemplo.com/v1/pagamentos" value={form.url} onChange={set('url')} spellCheck="false" />
        </Field>
        <Field label="Como ele reconhece você">
          <select value={form.auth} onChange={set('auth')}>
            {Object.entries(auths).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
          </select>
        </Field>
        {form.auth === 'header' && (
          <Field label="Nome do cabeçalho" hint="Como está na documentação, por exemplo X-Api-Key.">
            <input required maxLength={100} pattern="[A-Za-z0-9\-_]+" title="Letras, números e traços" value={form.header} onChange={set('header')} spellCheck="false" />
          </Field>
        )}
        {form.auth === 'basic' && <Field label="Usuário"><input required maxLength={200} autoComplete="off" value={form.user} onChange={set('user')} /></Field>}
        {form.auth !== 'none' && (
          <Field label={form.auth === 'basic' ? 'Senha' : 'Chave'} hint="Use uma que só leia, se o sistema tiver. Ela fica guardada no servidor e não aparece de novo aqui.">
            <PasswordInput required={form.auth !== 'basic'} autoComplete="off" value={form.secret} onChange={set('secret')} />
          </Field>
        )}
        <Field label="Moeda">
          <select value={form.currency} onChange={set('currency')}>
            <option value="BRL">Real (BRL)</option>
            <option value="USD">Dólar (USD)</option>
            <option value="EUR">Euro (EUR)</option>
          </select>
        </Field>
        {problem ? <Notice tone="error"><p>{problem}</p></Notice> : <Failure error={ask.error} />}
        {!preview && (
          <div className="actions">
            <Button type="submit" kind="solid" busy={ask.busy} busyLabel="Lendo a API…">Ver o que vem</Button>
            <LinkButton kind="quiet" href={href('fontes')}>Cancelar</LinkButton>
          </div>
        )}
      </form>

      {preview && preview.count === 0 && (
        <Notice title={`Nada nos últimos ${plural(days, 'dia', 'dias')}`}>
          <p>A API respondeu, mas a lista veio vazia. Sem nenhuma linha não dá para reconhecer os campos.</p>
          {days < 90 && <Button busy={ask.busy} onClick={() => start(90)}>Procurar nos últimos 90 dias</Button>}
        </Notice>
      )}

      {preview && preview.count > 0 && (
        <form className="form" onSubmit={(e) => { e.preventDefault(); save.run() }}>
          <h3>{plural(preview.count, 'linha lida', 'linhas lidas')}. Confira se é isto mesmo.</h3>
          <Sample preview={preview} />
          <Fields preview={preview} config={config} busy={ask.busy} onChange={change} onList={(records_path) => ask.run({ url: form.url.trim(), records_path }, true)} />
          <Cents preview={preview} config={config} currency={form.currency} onChange={change} />
          <Kinds preview={preview} config={config} busy={ask.busy} onChange={change} />
          <Reach key={JSON.stringify([config.pages, config.period])} preview={preview} config={config} busy={ask.busy} onChange={change} />
          {config.period ? (
            <Field label="Dias buscados a cada vez" hint="Um pagamento que mude dentro desse prazo ainda é visto.">
              <input type="number" min={1} max={90} required value={days} onChange={(e) => setDays(e.target.value)} />
            </Field>
          ) : <p className="note">O endereço não tem datas. O Tract lê a lista inteira a cada vez e guarda só o que for novo.</p>}
          <Field label="Nome da fonte" hint="Como você chama esse sistema no dia a dia.">
            <input required maxLength={120} value={form.name} onChange={set('name')} />
          </Field>
          <Failure error={save.error} />
          <div className="actions">
            <Button type="submit" kind="solid" disabled={!ready || ask.busy} busy={save.busy} busyLabel="Buscando os primeiros dados…">Salvar e buscar</Button>
            <LinkButton kind="quiet" href={href('fontes')}>Cancelar</LinkButton>
          </div>
          <p className="note">Depois disso a busca roda sozinha todo dia. O Tract só lê: nada muda no outro sistema.</p>
        </form>
      )}
    </div>
  )
}

function Sample({ preview }) {
  return (
    <>
      {preview.records.length > 0 && (
        <ul className="preview">
          {preview.records.map((r, i) => (
            <li key={i}><span>{day(r.occurred_at)}</span><span>{[r.reference, r.description].filter(Boolean).join(', ') || lineTitle(r)}</span><span>{money(r.amount, r.currency)}</span></li>
          ))}
        </ul>
      )}
      <Rejected ingest={preview} open />
      {preview.repeated_ids > 0 && (
        <Notice tone="error">
          <p>{plural(preview.repeated_ids, 'linha seria perdida', 'linhas seriam perdidas')}: o identificador se repete. Escolha um campo que seja único em cada linha.</p>
        </Notice>
      )}
    </>
  )
}

function Fields({ preview, config, busy, onChange, onList }) {
  const option = (f) => <option key={f.path} value={f.path}>{f.path}: {f.sample.slice(0, 40)}</option>
  return (
    <>
      {preview.lists.length > 1 && (
        <Field label="Lista">
          <select disabled={busy} value={config.records_path || ''} onChange={(e) => onList(e.target.value)}>
            {preview.lists.map((l) => <option key={l.path} value={l.path}>{l.path || 'A resposta inteira'} ({plural(l.count, 'linha', 'linhas')})</option>)}
          </select>
        </Field>
      )}
      {fields.map(({ name, label, hint, required }) => (
        <Field key={name} label={required ? label : `${label} (opcional)`} hint={hint}>
          <select disabled={busy} required={required} value={config.field_map?.[name] || ''} onChange={(e) => onChange(pick(config, name, e.target.value))}>
            <option value="">{required ? 'Escolha' : 'Não tem'}</option>
            {preview.fields.map(option)}
          </select>
        </Field>
      ))}
    </>
  )
}

// Cents asks the one thing no program can know: 12990 may be 129,90.
function Cents({ preview, config, currency, onChange }) {
  const example = centsExample(preview, config)
  if (!example || !(preview.ask_cents || config.amount_format === 'minor')) return null
  return (
    <Choice
      label={`Na API está ${example.raw}. Isso quer dizer`} value={config.amount_format === 'minor' ? 'minor' : 'plain'}
      onChange={(amount_format) => onChange({ ...config, amount_format })}
      options={[['minor', money(example.cents, currency)], ['plain', money(example.whole, currency)]]}
    />
  )
}

function Kinds({ preview, config, busy, onChange }) {
  const values = kindsToAsk(preview, config)
  if (values.length === 0) return null
  const out = config.outgoing || []
  const toggle = (v) => onChange({ ...config, outgoing: out.includes(v) ? out.filter((o) => o !== v) : [...out, v] })
  return (
    <fieldset className="kinds" disabled={busy}>
      <legend>Quais destes são dinheiro que sai?</legend>
      {values.map((v) => <label key={v} className="check"><input type="checkbox" checked={out.includes(v)} onChange={() => toggle(v)} />{v}</label>)}
      <p className="hint">Sem nenhum marcado, vale o sinal que vier no valor.</p>
    </fieldset>
  )
}

// Reach is how far the reading goes: the other pages, and the days.
function Reach({ preview, config, busy, onChange }) {
  const [pages, setPages] = useState({ by: '', param: '', next: '', ...config.pages })
  const [period, setPeriod] = useState({ from: '', to: '', format: 'date', ...config.period })
  const said = pagesSay(preview)
  const test = () => {
    const { by, param, next, ...rest } = pages
    onChange({
      ...config,
      pages: by ? { ...rest, by, ...(by !== 'link' && { param: param.trim() }), ...(['cursor', 'last_id', 'link'].includes(by) && { next: next.trim() }) } : undefined,
      period: period.from.trim() ? { ...period, from: period.from.trim(), to: period.to.trim() } : undefined,
    })
  }
  const text = (state, setState, key) => ({ value: state[key], maxLength: 120, spellCheck: 'false', onChange: (e) => setState({ ...state, [key]: e.target.value }) })
  return (
    <>
      {said.ok !== false ? <p className="note">{said.text}</p> : <Notice tone="error"><p>{said.text}</p></Notice>}
      <details className="options" open={said.ok === false}>
        <summary>Páginas e datas</summary>
        <Field label="Como pedir a próxima página">
          <select value={pages.by} onChange={(e) => setPages({ ...pages, by: e.target.value })}>
            {Object.entries(pageWays).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
          </select>
        </Field>
        {pages.by && pages.by !== 'link' && <Field label="Nome do parâmetro" hint="O que vai no endereço, como page ou offset."><input {...text(pages, setPages, 'param')} /></Field>}
        {['cursor', 'link'].includes(pages.by) && <Field label="Onde está na resposta" hint="O caminho com pontos, como meta.next_cursor."><input {...text(pages, setPages, 'next')} /></Field>}
        {pages.by === 'last_id' && <Field label="Campo do identificador"><input {...text(pages, setPages, 'next')} /></Field>}
        <Field label="Parâmetro da data inicial (opcional)" hint="Como start_date. Com ele, a busca traz só os dias que interessam."><input {...text(period, setPeriod, 'from')} /></Field>
        <Field label="Parâmetro da data final (opcional)"><input {...text(period, setPeriod, 'to')} /></Field>
        <Field label="Formato da data">
          <select value={period.format || 'date'} onChange={(e) => setPeriod({ ...period, format: e.target.value })}>
            <option value="date">2027-01-31</option>
            <option value="br">31/01/2027</option>
            <option value="datetime">2027-01-31T00:00:00Z</option>
            <option value="unix">Segundos (unix)</option>
            <option value="unix_ms">Milissegundos (unix)</option>
          </select>
        </Field>
        <Button busy={busy} busyLabel="Testando…" onClick={test}>Testar de novo</Button>
      </details>
    </>
  )
}
