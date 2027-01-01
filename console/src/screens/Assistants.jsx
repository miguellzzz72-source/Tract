import { useEffect, useState } from 'react'
import { assistants } from '../api.js'
import { localDate, moment } from '../format.js'
import { example, guides, problemOf, reads, takeKept } from '../assistants.js'
import { href, useRoute } from '../router.js'
import { useSession } from '../session.jsx'
import { Copyable } from '../ui/Copyable.jsx'
import { useAction, useLoad } from '../ui/hooks.js'
import { Icon } from '../ui/Icon.jsx'
import { Button, Choice, Confirm, Empty, Failure, LinkButton, Loaded, Loading, Notice, Page, Section } from '../ui/parts.jsx'
import { Gate } from './SignIn.jsx'

// The screens' addresses. The server sends people to the second one; see AskAssistantAccess.
export const ASSISTANTS = 'assistentes'
export const AUTHORIZE = 'autorizar'

export function Assistants() {
  const state = useLoad(assistants.list, [])
  const { isOwner } = useSession()
  return (
    <Page title="Assistentes" lead="Pergunte ao Claude ou ao ChatGPT sobre a sua conciliação. Eles leem direto daqui e não mudam nada.">
      <Loaded state={state} rows={4}>
        {({ enabled, address, assistants: list }) => (enabled
          ? (
            <>
              {list.length > 0 && (
                <Section title="Ligados agora" note={isOwner ? 'De todas as pessoas desta conta.' : undefined}>
                  <ul className="rows">{list.map((item) => <Connected key={item.assistant_id} item={item} onChange={state.reload} />)}</ul>
                </Section>
              )}
              <Connect address={address} />
              <Section split title="O que perguntar" note="A resposta usa os números da conta, com as datas e os valores de cada linha.">
                <ul className="examples">{example.map((text) => <li key={text}>{text}</li>)}</ul>
              </Section>
            </>
          )
          : (
            <Notice title="Falta um ajuste no servidor">
              <p>O Tract ainda não sabe em que endereço público ele está. Quem cuida do servidor define <code>TRACT_CONSOLE_URL</code>, como <code>https://tract.suaempresa.com.br/app/</code>, e reinicia.</p>
            </Notice>
          ))}
      </Loaded>
    </Page>
  )
}

function Connect({ address }) {
  const [which, setWhich] = useState('claude')
  const guide = guides[which]
  return (
    <Section split title="Ligar um assistente" note="Ele lê o mesmo que você lê aqui. Não vê senhas, chaves nem cobranças, e você desliga quando quiser.">
      <Choice label="Assistente" value={which} onChange={setWhich} options={Object.entries(guides).map(([key, g]) => [key, g.name])} />
      <p className="note">{guide.plans}</p>
      <ol className="steps-to">{guide.steps.map((step) => <li key={step}>{step}</li>)}</ol>
      <Copyable label="Endereço do Tract" value={address} />
      <p className="note">Cole o endereço na tela de {guide.place}. Numa conversa ele não funciona: o assistente responde que não tem acesso.</p>
      <div><LinkButton href={guide.url} target="_blank" rel="noreferrer">{guide.open}</LinkButton></div>
    </Section>
  )
}

function Connected({ item, onChange }) {
  const { user } = useSession()
  const end = useAction(async () => {
    await assistants.disconnect(item.assistant_id)
    onChange()
  })
  const used = moment(item.last_used_at)
  return (
    <li className="row">
      <div>
        <span className="row-title">{item.name}</span>
        <span className="row-sub">{item.user_id === user.user_id ? 'Ligado por você' : `Ligado por ${item.person}`} em {localDate(item.connected_at)}</span>
        <span className="row-sub">{used ? `Leu a conta em ${used}` : 'Ainda não leu nada'}</span>
        <Failure error={end.error} />
      </div>
      <div className="row-end">
        <Confirm label="Desligar" question={`O ${item.name} para de ler a conta na hora.`} confirmLabel="Desligar" busy={end.busy} onConfirm={end.run} />
      </div>
    </li>
  )
}

// Authorize is where somebody decides if an assistant may read the account. The assistant
// opened this page, so it has the page to itself and every way out goes back to it.
export function Authorize() {
  const { params } = useRoute()
  const [asked] = useState(() => Object.fromEntries(params))
  const state = useLoad(() => assistants.request(asked), [])
  useEffect(() => takeKept(), [])
  const leave = (to) => window.location.assign(to)
  // It asked wrong, which is for its makers to know: there is nothing to decide.
  const wrong = state.data?.redirect_to
  useEffect(() => { if (wrong) leave(wrong) }, [wrong])

  if (state.error) {
    return (
      <Gate title="Não dá para ligar este assistente">
        <Failure error={state.error} />
        <p className="lead">{problemOf(state.error.code)}</p>
        <div className="actions"><LinkButton kind="solid" href={href(ASSISTANTS)}>Ver como ligar</LinkButton></div>
      </Gate>
    )
  }
  if (!state.data || wrong) return <div className="gate"><main><Loading label="Conferindo quem está pedindo" rows={3} /></main></div>
  return <Decide who={state.data} asked={asked} leave={leave} />
}

function Decide({ who, asked, leave }) {
  const { user, can } = useSession()
  const [done, setDone] = useState(false)
  const answer = useAction(async (allow) => {
    const { redirect_to: to } = await assistants.answer({ ...asked, allow })
    setDone(allow)
    leave(to)
  })
  if (done) {
    return (
      <Gate title={`${who.name} ligado`}>
        <p className="lead">Volte para ele e pergunte o que não bateu. Esta janela já pode ser fechada.</p>
        <div className="actions"><LinkButton href={href(ASSISTANTS)}>Ver os assistentes</LinkButton></div>
      </Gate>
    )
  }
  return (
    <Gate title={`Deixar o ${who.name} ler a sua conta?`}>
      <p className="lead">Você está como {user.email}. Quem pede é {who.host}{who.local ? ', por um programa neste computador' : ''}.</p>
      <ul className="grants">
        {reads(can).map(([text, yes]) => <li key={text} className={yes ? 'yes' : 'no'}><Icon name={yes ? 'feito' : 'fechar'} /><span>{text}</span></li>)}
      </ul>
      <p className="note">O que ele ler vai para {who.host} e segue as regras de privacidade de lá. Permita só se foi você quem começou.</p>
      <Failure error={answer.error} />
      <div className="ways">
        <Button kind="solid" busy={answer.busy} busyLabel="Ligando…" onClick={() => answer.run(true)}>Permitir leitura</Button>
        <Button disabled={answer.busy} onClick={() => answer.run(false)}>Não permitir</Button>
      </div>
    </Gate>
  )
}
