import { useState } from 'react'
import { auth, sso } from '../api.js'
import { localDate } from '../format.js'
import { useSession } from '../session.jsx'
import { domainOf, issuerFor, issuerProblem, providerOf, ssoReason } from '../sso.js'
import { roles } from '../texts.js'
import { useAction, useLoad } from '../ui/hooks.js'
import { Button, Choice, Confirm, Denied, Failure, Field, Loaded, Notice, Page, PasswordInput, Section } from '../ui/parts.jsx'

// The screen's address. The server sends people back to it when a sign-in fails.
export const SSO = 'login-da-empresa'

export function Sso({ id }) {
  const { isOwner } = useSession()
  const reason = ssoReason(id)
  return (
    <Page title="Login da empresa" lead="As pessoas entram no Tract com a conta de trabalho, sem outra senha para guardar.">
      {reason && <Notice tone="error" title="O teste não entrou"><p>{reason}</p></Notice>}
      {isOwner ? <Manage /> : <Denied what="Só donos da conta configuram o login da empresa." />}
    </Page>
  )
}

function Manage() {
  const state = useLoad(sso.get, [])
  return (
    <Loaded state={state} rows={4}>
      {({ return_url: returnUrl, connection, dns_record: record }) => {
        if (!returnUrl) {
          return (
            <Notice title="Falta um ajuste no servidor">
              <p>O Tract ainda não sabe em que endereço público ele está. Quem cuida do servidor define <code>TRACT_CONSOLE_URL</code>, como <code>https://tract.suaempresa.com.br/app/</code>, e reinicia.</p>
            </Notice>
          )
        }
        return (
          <>
            {connection && <Progress connection={connection} record={record} onChange={state.reload} />}
            <Setup key={connection?.updated_at || 'new'} connection={connection} returnUrl={returnUrl} onChange={state.reload} />
            {connection && <Remove onChange={state.reload} />}
          </>
        )
      }}
    </Loaded>
  )
}

function Copyable({ label, value }) {
  const [copied, setCopied] = useState(false)
  const copy = useAction(async () => {
    await navigator.clipboard.writeText(value)
    setCopied(true)
  })
  return (
    <div className="copyable">
      <span className="row-sub">{label}</span>
      <code>{value}</code>
      <Button kind="quiet" onClick={copy.run} aria-label={`Copiar ${label.toLowerCase()}`}>{copied ? 'Copiado' : 'Copiar'}</Button>
      <Failure error={copy.error} />
    </div>
  )
}

// Progress is what is left to do after the provider was saved, one thing at a time.
function Progress({ connection, record, onChange }) {
  const { user } = useSession()
  const verify = useAction(async () => {
    await sso.verify()
    onChange()
  })
  const attempt = useAction(async () => window.location.assign((await auth.sso(user.email)).url))
  const toggle = useAction(async () => {
    await sso.save({ ...connection, required: !connection.required })
    onChange()
  })

  if (!connection.domain_verified_at) {
    return (
      <Section split title={`Prove que ${connection.domain} é da empresa`} note="Enquanto isso não for feito, ninguém entra por aqui. É o que impede outra empresa de usar o seu domínio.">
        <p>No site onde o domínio foi comprado, abra a zona de DNS e crie este registro do tipo {record.type}:</p>
        <Copyable label="Nome" value={record.name} />
        <Copyable label="Valor" value={record.value} />
        <p className="note">Alguns sites completam o domínio sozinhos. Neles, o nome é só <code>_tract</code>.</p>
        <Failure error={verify.error} />
        <div><Button kind="solid" busy={verify.busy} busyLabel="Procurando…" onClick={verify.run}>Verificar domínio</Button></div>
      </Section>
    )
  }
  if (!connection.tested_at) {
    const mine = domainOf(user.email) === connection.domain
    return (
      <Section split title="Teste uma vez" note={`O domínio ${connection.domain} está confirmado.`}>
        {mine ? (
          <>
            <p>Você vai ao login da empresa com {user.email} e volta já dentro do Tract. Sua senha continua valendo.</p>
            <Failure error={attempt.error} />
            <div><Button kind="solid" busy={attempt.busy} busyLabel="Abrindo…" onClick={attempt.run}>Entrar pelo login da empresa</Button></div>
          </>
        ) : (
          <p>Seu e-mail não é de {connection.domain}. Peça a alguém de lá para abrir o Tract, digitar o e-mail de trabalho e escolher <strong>Entrar com o login da empresa</strong>.</p>
        )}
      </Section>
    )
  }
  return (
    <Section split title="Funcionando" note={`Quem tem e-mail @${connection.domain} já pode entrar. O primeiro login foi em ${localDate(connection.tested_at)}.`}>
      <p>{connection.required
        ? 'A senha está desligada para todos, menos para os donos da conta. Eles mantêm a senha para o caso de o login da empresa sair do ar.'
        : 'Por enquanto a senha também funciona. Se desligar, só os donos da conta continuam com ela, para o caso de o login da empresa sair do ar.'}</p>
      <Failure error={toggle.error} />
      <div>
        {connection.required
          ? <Button busy={toggle.busy} onClick={toggle.run}>Aceitar senha de novo</Button>
          : <Confirm kind="outline" label="Desligar a senha" question="Quem entrou com senha e não é dono sai agora e volta pelo login da empresa." confirmLabel="Desligar a senha" busy={toggle.busy} onConfirm={toggle.run} />}
      </div>
    </Section>
  )
}

const providers = { google: 'Google Workspace', microsoft: 'Microsoft 365', other: 'Outro' }

const help = {
  google: 'No Google Cloud, em APIs e serviços, Credenciais, crie um ID do cliente OAuth do tipo Aplicativo da Web. Na tela de consentimento, escolha Interno.',
  microsoft: 'No portal do Microsoft Entra, em Registros de aplicativo, crie um registro só para esta organização, com a plataforma Web. O segredo fica em Certificados e segredos.',
  other: 'Serve para Okta, Auth0, Keycloak, JumpCloud e outros que falam OpenID Connect. Crie um aplicativo Web com código de autorização.',
}

function Setup({ connection, returnUrl, onChange }) {
  const { user } = useSession()
  const saved = connection ? providerOf(connection.issuer) : { provider: 'google', value: '' }
  const [form, setForm] = useState({
    ...saved, client_id: connection?.client_id || '', client_secret: '',
    domain: connection?.domain || domainOf(user.email), default_role: connection ? connection.default_role : 'viewer',
  })
  const [checked, setChecked] = useState(false)
  const set = (key) => (e) => setForm({ ...form, [key]: e.target.value })
  const problem = issuerProblem(form.provider, form.value)
  const issuer = issuerFor(form.provider, form.value)
  const sameClient = connection && issuer === connection.issuer && form.client_id.trim() === connection.client_id
  const startsOver = connection && (!sameClient || form.domain.trim().toLowerCase() !== connection.domain)
  const save = useAction(async () => {
    await sso.save({
      issuer, client_id: form.client_id, client_secret: form.client_secret, domain: form.domain, default_role: form.default_role,
      required: Boolean(connection?.required && !startsOver),
    })
    onChange()
  })
  return (
    <Section split title={connection ? 'Configuração' : 'Escolha onde a empresa tem as contas'}>
      <form className="form" autoComplete="off" onSubmit={(e) => { e.preventDefault(); setChecked(true); if (!problem) save.run() }}>
        <Choice label="Onde a empresa tem as contas" options={Object.entries(providers)} value={form.provider} onChange={(provider) => setForm({ ...form, provider, value: provider === saved.provider ? saved.value : '' })} />
        <p className="note">{help[form.provider]}</p>
        <Copyable label="Endereço de retorno" value={returnUrl} />
        {form.provider === 'microsoft' && (
          <Field label="ID do diretório (locatário)" error={checked && problem}>
            <input required autoComplete="off" spellCheck={false} value={form.value} onChange={set('value')} />
          </Field>
        )}
        {form.provider === 'other' && (
          <Field label="Endereço do emissor" hint="Também chamado de issuer." error={checked && problem}>
            <input required autoComplete="off" spellCheck={false} placeholder="https://empresa.okta.com" value={form.value} onChange={set('value')} />
          </Field>
        )}
        <Field label="ID do cliente">
          <input required autoComplete="off" spellCheck={false} maxLength={500} value={form.client_id} onChange={set('client_id')} />
        </Field>
        <Field label="Segredo do cliente" hint={sameClient ? 'Deixe em branco para manter o que está guardado.' : 'Fica guardado e não aparece de novo.'}>
          <PasswordInput required={!sameClient} autoComplete="new-password" maxLength={500} value={form.client_secret} onChange={set('client_secret')} />
        </Field>
        <Field label="Domínio do e-mail da empresa">
          <input required autoComplete="off" spellCheck={false} placeholder="empresa.com.br" value={form.domain} onChange={set('domain')} />
        </Field>
        <Field label="Quem entra pela primeira vez" hint="Você muda o papel de cada pessoa em Usuários.">
          <select value={form.default_role} onChange={set('default_role')}>
            <option value="viewer">Entra como {roles.viewer.name}: {roles.viewer.can.toLowerCase()}</option>
            <option value="finance">Entra como {roles.finance.name}: concilia, resolve achados e assina fechamentos</option>
            <option value="">Só entra quem já tem cadastro em Usuários</option>
          </select>
        </Field>
        {startsOver && <Notice><p>Mudar o provedor, o cliente ou o domínio encerra as sessões abertas pelo login da empresa. Será preciso testar de novo.</p></Notice>}
        <Failure error={save.error} />
        <Button type="submit" kind={connection ? 'outline' : 'solid'} busy={save.busy} busyLabel="Conferindo com o provedor…">{connection ? 'Salvar mudanças' : 'Salvar e continuar'}</Button>
      </form>
    </Section>
  )
}

function Remove({ onChange }) {
  const remove = useAction(async () => {
    await sso.remove()
    onChange()
  })
  return (
    <Section split title="Parar de usar">
      <Failure error={remove.error} />
      <div>
        <Confirm
          label="Remover login da empresa" confirmLabel="Remover" busy={remove.busy} onConfirm={remove.run}
          question="Quem entrou por ele sai agora. Quem nunca teve senha precisa que um dono defina uma em Usuários."
        />
      </div>
    </Section>
  )
}
