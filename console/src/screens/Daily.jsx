import { useState } from 'react'
import { notices } from '../api.js'
import { moment } from '../format.js'
import { here, nameOf, remember, remembered, subscribe, unsubscribe } from '../notices.js'
import { useAction, useLoad } from '../ui/hooks.js'
import { Mark } from '../ui/Mark.jsx'
import { Button, Confirm, Failure, Loaded, Notice, Page, Section } from '../ui/parts.jsx'

// The screen's address.
export const DAILY = 'resumo'

const example = { title: '2 casos novos para ver', body: 'R$ 310,00 fora do lugar. 46 de 48 linhas com par.' }

export function Daily() {
  const state = useLoad(async () => {
    const [now, mine] = await Promise.all([notices.today(), notices.devices()])
    return { now, ...mine }
  }, [])
  return (
    <Page title="Resumo do dia" lead="Às 8h, o Tract conta no seu celular como está o dinheiro. Só quando houver novidade.">
      <Loaded state={state} rows={4}>
        {({ now, enabled, public_key: key, devices }) => (enabled
          ? (
            <>
              <Here publicKey={key} devices={devices} notice={now.notice} reload={state.reload} />
              {devices.length > 0 && <Devices devices={devices} reload={state.reload} />}
            </>
          )
          : <Notice title="Falta o banco de dados"><p>Este servidor não consegue mandar avisos agora. Fale com quem cuida dele.</p></Notice>)}
      </Loaded>
    </Page>
  )
}

// Card is the notice as it looks on a locked phone.
function Card({ notice }) {
  const { title, body } = notice || example
  return (
    <figure className="lock">
      <div className="lock-card">
        <Mark />
        <div>
          <p className="lock-from"><span>Tract</span><span>agora</span></p>
          <p className="lock-title">{title}</p>
          <p>{body}</p>
        </div>
      </div>
      <figcaption>{notice ? 'O que chegaria agora.' : 'Um exemplo. Hoje ainda não há novidade para contar.'}</figcaption>
    </figure>
  )
}

function Here({ publicKey, devices, notice, reload }) {
  const mine = devices.find((d) => d.device_id === remembered())
  const can = here()
  return (
    <Section split title="Neste aparelho" note="O aviso vai cifrado. Quem o leva até o celular, como o Google ou a Apple, não consegue ler.">
      <Card notice={notice} />
      {mine ? <On device={mine} reload={reload} /> : <Off can={can} publicKey={publicKey} reload={reload} />}
    </Section>
  )
}

function Off({ can, publicKey, reload }) {
  const [money, setMoney] = useState(true)
  const [refused, setRefused] = useState(false)
  const turnOn = useAction(async () => {
    const subscription = await subscribe(publicKey)
    setRefused(!subscription)
    if (!subscription) return
    const device = await notices.add({ name: nameOf(navigator.userAgent), show_money: money, subscription })
    remember(device.device_id)
    await notices.test(device.device_id)
    reload()
  })
  if (can === 'install') return <Install />
  if (can === 'no') return <p>Este navegador não recebe avisos. Abra o Tract no Chrome, no Edge, no Firefox ou no Safari.</p>
  if (can === 'denied' || refused) return <Denied />
  return (
    <>
      <label className="check">
        <input type="checkbox" checked={money} onChange={(e) => setMoney(e.target.checked)} />
        <span>Mostrar valores. O aviso aparece mesmo com a tela bloqueada.</span>
      </label>
      <Failure error={turnOn.error} />
      <div className="actions"><Button kind="solid" busy={turnOn.busy} busyLabel="Ligando…" onClick={turnOn.run}>Ligar o resumo</Button></div>
      <p className="hint">O navegador vai pedir permissão. Em seguida chega um aviso de teste.</p>
    </>
  )
}

const Install = () => (
  <>
    <p>No iPhone, os avisos só chegam para quem põe o Tract na tela de início:</p>
    <ol className="steps-to">
      <li>No Safari, toque em Compartilhar.</li>
      <li>Escolha Adicionar à Tela de Início.</li>
      <li>Abra o Tract pelo ícone novo, entre e volte a esta tela.</li>
    </ol>
  </>
)

const Denied = () => (
  <Notice title="O navegador está bloqueando os avisos">
    <p>Toque no ícone ao lado do endereço do site, abra as permissões e libere as notificações. Depois recarregue esta página.</p>
  </Notice>
)

function On({ device, reload }) {
  const [sent, setSent] = useState(false)
  const test = useAction(async () => {
    setSent(false)
    try {
      await notices.test(device.device_id)
      setSent(true)
    } catch (error) {
      // The browser forgot it, so the screen offers to turn it on again.
      if (error.code === 'CONSOLE_DEVICE_GONE') { remember(''); reload() }
      throw error
    }
  })
  return (
    <>
      <p><strong>Ligado.</strong> {device.last_sent_at ? `O último aviso saiu em ${moment(device.last_sent_at)}.` : 'O primeiro chega às 8h do dia que tiver novidade.'}</p>
      <Money device={device} reload={reload} />
      <Failure error={test.error} />
      <div className="actions">
        <Button busy={test.busy} busyLabel="Mandando…" onClick={test.run}>Mandar um teste</Button>
        <Remove device={device} reload={reload} />
      </div>
      <p role="status" className="hint">{sent && 'Mandado. Se não apareceu, veja se o celular está em Não perturbe ou com os avisos do navegador desligados.'}</p>
    </>
  )
}

function Money({ device, reload }) {
  const change = useAction(async (show) => {
    await notices.change(device.device_id, { show_money: show })
    reload()
  })
  return (
    <>
      <label className="check">
        <input type="checkbox" checked={device.show_money} disabled={change.busy} onChange={(e) => change.run(e.target.checked)} />
        <span>Mostrar valores com a tela bloqueada</span>
      </label>
      <Failure error={change.error} />
    </>
  )
}

function Remove({ device, reload }) {
  const mine = device.device_id === remembered()
  const remove = useAction(async () => {
    await notices.remove(device.device_id)
    if (mine) {
      remember('')
      await unsubscribe()
    }
    reload()
  })
  return (
    <>
      <Confirm label="Desligar" question="O resumo para de chegar neste aparelho." confirmLabel="Desligar" busy={remove.busy} onConfirm={remove.run} />
      <Failure error={remove.error} />
    </>
  )
}

function Devices({ devices, reload }) {
  const others = devices.filter((d) => d.device_id !== remembered())
  if (others.length === 0) return null
  return (
    <Section title="Seus outros aparelhos" note="Só você vê e desliga os seus.">
      <ul className="rows">
        {others.map((d) => (
          <li key={d.device_id} className="row">
            <div>
              <span className="row-title">{d.name}</span>
              <span className="row-sub">{d.last_sent_at ? `Último aviso em ${moment(d.last_sent_at)}` : 'Nenhum aviso ainda'}{d.show_money ? '' : ', sem valores'}</span>
            </div>
            <div className="row-end"><Remove device={d} reload={reload} /></div>
          </li>
        ))}
      </ul>
    </Section>
  )
}
