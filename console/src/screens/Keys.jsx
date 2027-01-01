import { useState } from 'react'
import { keys } from '../api.js'
import { localDate, moment } from '../format.js'
import { useSession } from '../session.jsx'
import { useAction, useLoad } from '../ui/hooks.js'
import { Button, Confirm, Denied, Empty, Failure, Field, Loaded, Notice, Page, Section } from '../ui/parts.jsx'

const permissions = {
  read: { name: 'Só consultar a conciliação', scopes: ['reconciliation:read'] },
  write: { name: 'Enviar dados e conciliar', scopes: ['reconciliation:read', 'reconciliation:write'] },
  ledgerRead: { name: 'Só consultar o livro próprio', scopes: ['ledgers:read', 'balances:read', 'identities:read', 'transactions:read'] },
  ledgerWrite: { name: 'Registrar no livro próprio', scopes: ['ledgers:read', 'ledgers:write', 'balances:read', 'balances:write', 'identities:read', 'identities:write', 'transactions:read', 'transactions:write'] },
}

const lifetimes = { 30: '30 dias', 90: '90 dias', 365: '1 ano' }

export function Keys() {
  const { can } = useSession()
  if (!can('api-keys:read')) return <Page title="Chaves de API"><Denied what="Só donos da conta veem e criam chaves de API." /></Page>
  return <Manage />
}

function Manage() {
  const state = useLoad(keys.list, [])
  const [created, setCreated] = useState(null)
  return (
    <Page title="Chaves de API" lead="Para o seu sistema enviar extratos e lançamentos sem ninguém abrir o console.">
      {created
        ? <NewKey created={created} onDone={() => setCreated(null)} />
        : <Create onCreate={(key) => { setCreated(key); state.reload() }} />}
      <Loaded state={state} rows={3}>
        {(list) => list?.length ? (
          <Section title="Chaves desta conta">
            <ul className="rows">
              {[...list].sort((a, b) => b.created_at.localeCompare(a.created_at)).map((k) => <Key key={k.api_key_id} item={k} onRevoke={state.reload} />)}
            </ul>
          </Section>
        ) : <Empty title="Nenhuma chave nesta conta">Crie uma por sistema. Assim você revoga a de um sem parar os outros.</Empty>}
      </Loaded>
    </Page>
  )
}

function Create({ onCreate }) {
  const { user, can } = useSession()
  const [name, setName] = useState('')
  const [permission, setPermission] = useState('read')
  const [days, setDays] = useState('90')
  const create = useAction(async () => {
    // An hour less than the limit, so that a clock a little fast is not refused.
    const expires = new Date(Date.now() + (Number(days) * 24 - 1) * 3600 * 1000)
    onCreate(await keys.create({
      name: name.trim(), owner: user.owner_id, scopes: permissions[permission].scopes, expires_at: expires.toISOString(),
    }))
  })
  return (
    <Section split title="Nova chave" note="Ela será revogada se você for desativado, deixar de ser dono ou se outra pessoa trocar a sua senha.">
      <form className="form" onSubmit={(e) => { e.preventDefault(); create.run() }}>
        <Field label="Nome" hint="O sistema que vai usar. Aparece ao lado das decisões que ele tomar.">
          <input required maxLength={120} value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <Field label="O que ela pode fazer">
          <select value={permission} onChange={(e) => setPermission(e.target.value)}>
            {Object.entries(permissions).filter(([, p]) => p.scopes.every(can)).map(([key, p]) => <option key={key} value={key}>{p.name}</option>)}
          </select>
        </Field>
        <Field label="Validade">
          <select value={days} onChange={(e) => setDays(e.target.value)}>
            {Object.entries(lifetimes).map(([key, text]) => <option key={key} value={key}>{text}</option>)}
          </select>
        </Field>
        <Failure error={create.error} />
        <Button type="submit" kind="solid" busy={create.busy} busyLabel="Criando…">Criar chave</Button>
      </form>
    </Section>
  )
}

function NewKey({ created, onDone }) {
  const [copied, setCopied] = useState('')
  async function copy() {
    try {
      await navigator.clipboard.writeText(created.key)
      setCopied('Chave copiada.')
    } catch {
      setCopied('O navegador não deixou copiar. Selecione a chave e copie.')
    }
  }
  return (
    <Notice title={`Chave de ${created.name} criada`}>
      <p>Copie agora. Ela não aparece de novo, nem para você.</p>
      <p className="secret"><code>{created.key}</code></p>
      <div className="actions">
        <Button kind="solid" onClick={copy}>Copiar chave</Button>
        <Button onClick={onDone}>Já guardei</Button>
      </div>
      <p role="status">{copied}</p>
      <p className="note">Envie no cabeçalho <code>X-Tract-Key</code>.</p>
    </Notice>
  )
}

function describe(scopes = []) {
  const known = Object.values(permissions).find((p) => p.scopes.length === scopes.length && p.scopes.every((s) => scopes.includes(s)))
  return known ? known.name : scopes.join(', ')
}

function Key({ item, onRevoke }) {
  const revoke = useAction(async () => {
    await keys.revoke(item.api_key_id)
    onRevoke()
  })
  const expired = new Date(item.expires_at) < new Date()
  const used = moment(item.last_used_at)
  return (
    <li className="row">
      <div>
        <span className="row-title">{item.name}</span>
        <span className="row-sub">{describe(item.scopes)}</span>
        <span className="row-sub">{used ? `Usada em ${used}` : 'Nunca usada'}, criada em {localDate(item.created_at)}</span>
        <Failure error={revoke.error} />
      </div>
      <div className="row-end">
        {item.is_revoked ? 'Revogada' : expired ? 'Vencida' : (
          <>
            <p>Vale até {localDate(item.expires_at)}</p>
            <Confirm label="Revogar" question="Quem usa esta chave para na hora." confirmLabel="Revogar chave" busy={revoke.busy} onConfirm={revoke.run} />
          </>
        )}
      </div>
    </li>
  )
}
