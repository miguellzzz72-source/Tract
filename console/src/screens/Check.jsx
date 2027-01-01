import { useState } from 'react'
import { ledger, recon } from '../api.js'
import { compareFiles, TEMPLATE } from '../check.js'
import { go, href } from '../router.js'
import { SAMPLE_NAME, loadSample } from '../sample.js'
import { useSession } from '../session.jsx'
import { useAction, useLoad } from '../ui/hooks.js'
import { PlacePaper } from '../ui/Place.jsx'
import { useFile } from '../ui/FileField.jsx'
import { Paper, Papers } from '../ui/Papers.jsx'
import { Button, Denied, Failure, Field, Loaded, Notice, Page } from '../ui/parts.jsx'
import { Preview } from '../ui/Preview.jsx'
import { Rejected } from '../ui/Rejected.jsx'
import { rememberImport } from './Book.jsx'

// The screen's address. It is where somebody new starts.
export const CHECK = 'conferir'

export function Check() {
  const { can, canWrite, deployment } = useSession()
  const state = useLoad(async () => {
    // Without the ledger the two files still work, so not reading it is not a failure.
    const [sources, places] = await Promise.all([recon.sources(), can('transactions:read') ? ledger.balances().catch(() => []) : []])
    return { sources, places: places.filter((b) => b.currency === 'BRL') }
  }, [])
  if (!canWrite) return <Page title="Conferir"><Denied what="Seu papel é só de leitura. Alguém do financeiro confere os períodos." /></Page>
  return (
    <Page title="Conferir um período" lead="O que o banco diz de um lado, o que você vendeu do outro. O Tract compara linha por linha.">
      <Loaded state={state} rows={4}>
        {({ sources, places }) => (
          <>
            {deployment.candidate_source === 'ledger'
              ? <Notice title="Este servidor compara com o próprio ledger"><p>As vendas vêm das transações registradas nele. Para conferir, suba só o extrato em <a href={href('fontes')}>Fontes</a>.</p></Notice>
              : <Compare preview={deployment.preview} places={places} accounts={sources.filter((s) => s.kind === 'file' && s.active && s.name !== SAMPLE_NAME)} />}
          </>
        )}
      </Loaded>
    </Page>
  )
}

const NEW = 'nova'

// How many steps compareFiles announces.
const STEPS = 4

function Compare({ accounts, places, preview }) {
  const [chosen, setChosen] = useState(accounts[0]?.source_id || NEW)
  const account = accounts.find((s) => s.source_id === chosen)
  // The balance that is this account in the own ledger, or nothing to send a file of sales.
  const inLedger = (id) => places.some((b) => b.balance_id === id) ? id : ''
  const [place, setPlace] = useState(inLedger(account?.config?.balance_id))
  const [known, setKnown] = useState(null)
  const [name, setName] = useState('Conta principal')
  const [checked, setChecked] = useState(false)
  const [step, setStep] = useState('')
  const [done, setDone] = useState(0)
  const [unread, setUnread] = useState(null)
  // A Brazilian spreadsheet writes 1.234,56, and the server refuses a file that does not.
  const statement = useFile('br')
  const sales = useFile('br')

  const compare = useAction(async () => {
    setUnread(null)
    setDone(0)
    const onStep = (text) => {
      setStep(text)
      setDone((n) => n + 1 / STEPS)
    }
    const result = await compareFiles(recon, { account, known, name: name.trim() || 'Conta principal', statement, sales, balance: place, onStep, onAccount: setKnown })
    if (result.problem) {
      setUnread(result.rejected)
      return
    }
    if (!place) rememberImport()
    go('conciliacoes', result.run.run_id)
  })
  const sample = useAction(async () => go('conciliacoes', (await loadSample()).run_id))

  function submit(e) {
    e.preventDefault()
    setChecked(true)
    if (statement.file && !statement.problem && (place || (sales.file && !sales.problem))) compare.run()
  }

  return (
    <>
      <form className="check-files" onSubmit={submit} noValidate>
        <Papers progress={compare.busy ? done : 0}>
          <Paper side="bank" title="Extrato do banco" value={statement} checked={checked}
            hint="Baixe no site do banco, em exportar ou salvar. OFX é o melhor. Excel, CSV e PDF também servem." />
          {place ? <PlacePaper places={places} value={place} onChange={setPlace} /> : (
            <Paper side="sales" title="Suas vendas" value={sales} checked={checked}
              hint="A planilha do seu sistema, com data e valor. O número do pedido ajuda muito."
              aside={(
                <>
                  {places.length > 0 && <button type="button" className="text" onClick={() => setPlace(places[0].balance_id)}>Usar o meu livro próprio, sem planilha</button>}
                  <button type="button" className="text" onClick={saveTemplate}>Não tenho planilha: baixar um modelo</button>
                </>
              )} />
          )}
        </Papers>
        <Failure error={compare.error} />
        <Rejected ingest={compare.error?.body?.ingest} open />
        {unread && (
          <Notice tone="error" title="Não consegui ler a planilha de vendas">
            <p>Ela precisa de uma coluna de data e uma de valor. Compare com o modelo e envie de novo.</p>
            <Rejected ingest={{ rejected: unread.slice(0, 100), rejected_count: unread.length }} open />
          </Notice>
        )}
        <div className="check-go">
          {accounts.length > 0 && (
            <Field label="Conta">
              <select value={chosen} onChange={(e) => { setChosen(e.target.value); setPlace(inLedger(accounts.find((s) => s.source_id === e.target.value)?.config?.balance_id)) }}>
                {accounts.map((s) => <option key={s.source_id} value={s.source_id}>{s.name}</option>)}
                <option value={NEW}>Outra conta</option>
              </select>
            </Field>
          )}
          {chosen === NEW && !known && (
            <Field label="Nome da conta">
              <input required maxLength={120} value={name} onChange={(e) => setName(e.target.value)} />
            </Field>
          )}
          <Button type="submit" kind="solid" busy={compare.busy} busyLabel={step || 'Comparando…'}>Conferir agora</Button>
        </div>
        {preview && <Preview />}
      </form>
      <ul className="other-ways">
        <li>
          <h2>Só quero ver como fica</h2>
          <p>Dados inventados, de janeiro de 2020. Não se misturam com os seus.</p>
          <Button busy={sample.busy} busyLabel="Preparando…" onClick={sample.run}>Usar dados de exemplo</Button>
          <Failure error={sample.error} />
        </li>
        <li>
          <h2>Não quero baixar arquivo</h2>
          <p>Ligue Mercado Pago, Stripe, Pagar.me, AbacatePay ou Asaas, e o Tract busca todo dia.</p>
          <a className="button" href={href('fontes', null, { nova: '1' })}>Conectar uma conta</a>
        </li>
      </ul>
    </>
  )
}

function saveTemplate() {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(new Blob([TEMPLATE], { type: 'text/csv;charset=utf-8' }))
  link.download = 'modelo-de-vendas.csv'
  link.click()
  URL.revokeObjectURL(link.href)
}
