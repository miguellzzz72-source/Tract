import { useState } from 'react'
import { recon } from '../api.js'
import { compareFiles, TEMPLATE } from '../check.js'
import { go, href } from '../router.js'
import { SAMPLE_NAME, loadSample } from '../sample.js'
import { useSession } from '../session.jsx'
import { useAction, useLoad } from '../ui/hooks.js'
import { FileField, useFile } from '../ui/FileField.jsx'
import { Button, Denied, Failure, Field, Loaded, Notice, Page, Section } from '../ui/parts.jsx'
import { Preview } from '../ui/Preview.jsx'
import { Rejected } from '../ui/Rejected.jsx'
import { rememberImport } from './Book.jsx'

// The screen's address. It is where somebody new starts.
export const CHECK = 'conferir'

export function Check() {
  const { canWrite, deployment } = useSession()
  const state = useLoad(recon.sources, [])
  if (!canWrite) return <Page title="Conferir"><Denied what="Seu papel é só de leitura. Alguém do financeiro confere os períodos." /></Page>
  return (
    <Page title="Conferir um período" lead="Dois arquivos: o que o banco diz e o que você vendeu. O Tract compara linha por linha e mostra o que não bate.">
      {deployment.preview && <Preview />}
      <Loaded state={state} rows={4}>
        {(sources) => (
          <>
            {deployment.candidate_source === 'ledger'
              ? <Notice title="Este servidor compara com o próprio ledger"><p>As vendas vêm das transações registradas nele. Para conferir, suba só o extrato em <a href={href('fontes')}>Fontes</a>.</p></Notice>
              : <Compare accounts={sources.filter((s) => s.kind === 'file' && s.active && s.name !== SAMPLE_NAME)} />}
            <Section title="Usa Mercado Pago, Stripe, Pagar.me, AbacatePay ou Asaas?">
              <p>Conecte a conta e o Tract busca o extrato sozinho, todo dia.</p>
              <div><a href={href('fontes', null, { nova: '1' })}>Conectar em vez de subir arquivo</a></div>
            </Section>
          </>
        )}
      </Loaded>
    </Page>
  )
}

const NEW = 'nova'

function Compare({ accounts }) {
  const [chosen, setChosen] = useState(accounts[0]?.source_id || NEW)
  const account = accounts.find((s) => s.source_id === chosen)
  const [known, setKnown] = useState(null)
  const [name, setName] = useState('')
  const [checked, setChecked] = useState(false)
  const [step, setStep] = useState('')
  const [unread, setUnread] = useState(null)
  // A Brazilian spreadsheet writes 1.234,56, and the server refuses a file that does not.
  const statement = useFile('br')
  const sales = useFile('br')

  const compare = useAction(async () => {
    setUnread(null)
    const done = await compareFiles(recon, { account, known, name, statement, sales, onStep: setStep, onAccount: setKnown })
    if (done.problem) {
      setUnread(done.rejected)
      return
    }
    rememberImport()
    go('conciliacoes', done.run.run_id)
  })
  const sample = useAction(async () => go('conciliacoes', (await loadSample()).run_id))

  function submit(e) {
    e.preventDefault()
    setChecked(true)
    if (statement.file && sales.file && !statement.problem && !sales.problem) compare.run()
  }

  return (
    <Section>
      <form className="form check-files" onSubmit={submit}>
        {accounts.length > 0 && (
          <Field label="Conta">
            <select value={chosen} onChange={(e) => setChosen(e.target.value)}>
              {accounts.map((s) => <option key={s.source_id} value={s.source_id}>{s.name}</option>)}
              <option value={NEW}>Outra conta</option>
            </select>
          </Field>
        )}
        {chosen === NEW && !known && (
          <Field label="Nome da conta" hint="Como você a chama no dia a dia. Por exemplo, Itaú da loja.">
            <input required maxLength={120} value={name} onChange={(e) => setName(e.target.value)} />
          </Field>
        )}
        <FileField label="Extrato do banco" hint="Baixe no site do banco. Se houver escolha, prefira OFX. Excel e CSV também servem." value={statement} checked={checked} />
        <FileField label="Suas vendas" hint="A planilha do seu sistema ou do seu ERP, com data e valor. O número do pedido ajuda muito." value={sales} checked={checked} />
        <p className="note">Não tem essa planilha? <button type="button" className="text" onClick={saveTemplate}>Baixe um modelo</button> e preencha no Excel. Tarifas e saídas vão com sinal de menos.</p>
        <Failure error={compare.error} />
        <Rejected ingest={compare.error?.body?.ingest} open />
        {unread && (
          <Notice tone="error" title="Não consegui ler a planilha de vendas">
            <p>Ela precisa de uma coluna de data e uma de valor. Compare com o modelo e envie de novo.</p>
            <Rejected ingest={{ rejected: unread.slice(0, 100), rejected_count: unread.length }} open />
          </Notice>
        )}
        <Button type="submit" kind="solid" busy={compare.busy} busyLabel={step || 'Comparando…'}>Conferir agora</Button>
      </form>
      <div className="sample">
        <div>
          <h3>Quer ver antes com dados inventados?</h3>
          <p>O exemplo é de janeiro de 2020 e não se mistura com os seus arquivos.</p>
        </div>
        <Button busy={sample.busy} busyLabel="Preparando…" onClick={sample.run}>Usar dados de exemplo</Button>
        <Failure error={sample.error} />
      </div>
    </Section>
  )
}

function saveTemplate() {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(new Blob([TEMPLATE], { type: 'text/csv;charset=utf-8' }))
  link.download = 'modelo-de-vendas.csv'
  link.click()
  URL.revokeObjectURL(link.href)
}
