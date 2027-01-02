import { useState } from 'react'
import { ledger, recon } from '../api.js'
import { moment, plural } from '../format.js'
import { go, href } from '../router.js'
import { useSession } from '../session.jsx'
import { kinds } from '../texts.js'
import { useAction, useLoad } from '../ui/hooks.js'
import { Button, Choice, Empty, Failure, Field, LinkButton, Loaded, Page, PasswordInput, Section } from '../ui/parts.jsx'
import { PlaceField } from '../ui/Place.jsx'
import { AnyApi } from './AnyApi.jsx'
import { Book } from './Book.jsx'

const load = async () => {
  const [sources, ingests] = await Promise.all([recon.sources(), recon.ingests()])
  return { sources, ingests }
}

export function Sources({ adding, connecting }) {
  const { canWrite } = useSession()
  const state = useLoad(load, [])
  return (
    <Page
      title="Fontes"
      lead="De onde vêm os extratos: uma conta bancária ou um provedor de pagamento."
      action={canWrite && !adding && <LinkButton kind="solid" href={href('fontes', null, { nova: '1' })}>Nova fonte</LinkButton>}
    >
      {adding && canWrite && <NewSource key={String(connecting)} connecting={connecting} />}
      <Loaded state={state}>
        {({ sources, ingests }) => sources.length === 0 ? !adding && (
          <Empty
            title="Nenhuma fonte ainda"
            action={canWrite && <LinkButton kind="solid" href={href('fontes', null, { nova: '1' })}>Criar a primeira fonte</LinkButton>}
          >
            Crie uma fonte para cada conta que você confere. Para testar com dados inventados, use o exemplo na tela de início.
          </Empty>
        ) : (
          <Section>
            <ul className="rows">
              {sources.map((s) => {
                const last = ingests.find((i) => i.source_id === s.source_id)
                return (
                  <li key={s.source_id} className="row-link">
                    <a href={href('fontes', s.source_id)}>
                      <span className="row-title">{s.name}</span>
                      <span className="row-sub">{kinds[s.kind] || s.kind}, {s.currency}{s.active ? '' : ', desativada'}</span>
                    </a>
                    <p className="row-end">{last ? <LastIngest ingest={last} /> : 'Sem extrato'}</p>
                  </li>
                )
              })}
            </ul>
          </Section>
        )}
      </Loaded>
      <Book />
    </Page>
  )
}

function LastIngest({ ingest }) {
  if (ingest.status === 'failed') return `Falhou em ${moment(ingest.created_at)}`
  return `${plural(ingest.record_count, 'linha nova', 'linhas novas')} em ${moment(ingest.created_at)}`
}

const credentials = {
  asaas: 'Chave de API do Asaas',
  mercadopago: 'Access token do Mercado Pago',
  pagarme: 'Chave secreta do Pagar.me',
  stripe: 'Chave secreta da Stripe',
  abacatepay: 'Chave de API do AbacatePay',
}

function NewSource({ connecting }) {
  const [way, setWay] = useState(connecting ? 'provider' : 'file')
  return (
    <Section split title="Nova fonte">
      <Choice label="Como o extrato chega" value={way} onChange={setWay} options={[['file', 'Subir arquivo'], ['provider', 'Conectar provedor'], ['api', 'Outro sistema']]} />
      {way === 'file' ? <FileSource /> : way === 'provider' ? <ProviderSource /> : <AnyApi />}
    </Section>
  )
}

function FileSource() {
  const [name, setName] = useState('')
  const [currency, setCurrency] = useState('BRL')
  const create = useAction(async () => {
    const source = await recon.createSource({ name: name.trim(), kind: 'file', currency, precision: 100 })
    go('fontes', source.source_id)
  })
  return (
    <form className="form" onSubmit={(e) => { e.preventDefault(); create.run() }}>
      <Field label="Nome da conta" hint="Como você a chama no dia a dia, por exemplo Itaú conta movimento.">
        <input required autoFocus maxLength={120} value={name} onChange={(e) => setName(e.target.value)} />
      </Field>
      <Field label="Moeda">
        <select value={currency} onChange={(e) => setCurrency(e.target.value)}>
          <option value="BRL">Real (BRL)</option>
          <option value="USD">Dólar (USD)</option>
          <option value="EUR">Euro (EUR)</option>
        </select>
      </Field>
      <Failure error={create.error} />
      <div className="actions">
        <Button type="submit" kind="solid" busy={create.busy} busyLabel="Criando…">Criar e subir extrato</Button>
        <LinkButton kind="quiet" href={href('fontes')}>Cancelar</LinkButton>
      </div>
    </form>
  )
}

function ProviderSource() {
  const [provider, setProvider] = useState('asaas')
  const { can } = useSession()
  const [token, setToken] = useState('')
  const [place, setPlace] = useState('')
  const { data: places = [] } = useLoad(async () => (can('transactions:read') ? (await ledger.balances()).filter((b) => b.currency === 'BRL') : []), [])
  const [name, setName] = useState('')
  const connect = useAction(async () => {
    const { source, first_pull: notice } = await recon.connect(provider, { token: token.trim(), name: name.trim(), balance_id: place })
    setToken('')
    if (notice?.run_id) go('conciliacoes', notice.run_id)
    else go('fontes', source.source_id)
  })
  return (
    <form className="form" onSubmit={(e) => { e.preventDefault(); connect.run() }}>
      <Field label="Provedor">
        <select value={provider} onChange={(e) => setProvider(e.target.value)}>
          {Object.keys(credentials).map((key) => <option key={key} value={key}>{kinds[key]}</option>)}
        </select>
      </Field>
      <Field label={credentials[provider]} hint="A de produção, com permissão de leitura. Fica guardada no servidor e não aparece de novo aqui.">
        <PasswordInput required autoComplete="off" value={token} onChange={(e) => setToken(e.target.value)} />
      </Field>
      <Field label="Nome da fonte (opcional)">
        <input maxLength={120} value={name} onChange={(e) => setName(e.target.value)} />
      </Field>
      {places.length > 0 && <PlaceField label="Comparar com" places={places} value={place} onChange={setPlace} />}
      <Failure error={connect.error} />
      <div className="actions">
        <Button type="submit" kind="solid" busy={connect.busy} busyLabel="Buscando os primeiros dados…">Conectar e buscar</Button>
        <LinkButton kind="quiet" href={href('fontes')}>Cancelar</LinkButton>
      </div>
      <p className="note">O Tract testa a credencial na hora, busca os movimentos recentes e já roda a primeira conciliação.</p>
    </form>
  )
}
