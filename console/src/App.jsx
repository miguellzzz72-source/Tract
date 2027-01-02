import { Component, useEffect } from 'react'
import { SessionProvider, useSession } from './session.jsx'
import { BUY, fromParams, remember, remembered, toParams } from './intent.js'
import { keep, kept } from './assistants.js'
import { go, useRoute } from './router.js'
import { Shell } from './ui/Shell.jsx'
import { Button, Failure, LinkButton, Loading, Page } from './ui/parts.jsx'
import { FirstAccess, Gate, SignIn } from './screens/SignIn.jsx'
import { SIGN_UP, SignUp } from './screens/SignUp.jsx'
import { ConfirmEmail, FORGOT, Forgot, NEW_PASSWORD, NewPassword, CONFIRM } from './screens/Links.jsx'
import { Home } from './screens/Home.jsx'
import { Sources } from './screens/Sources.jsx'
import { SourceDetail } from './screens/SourceDetail.jsx'
import { Runs } from './screens/Runs.jsx'
import { RunDetail } from './screens/RunDetail.jsx'
import { Findings } from './screens/Findings.jsx'
import { Payments } from './screens/Payments.jsx'
import { CHECK, Check } from './screens/Check.jsx'
import { Checkout } from './screens/Checkout.jsx'
import { COMPANY, Company } from './screens/Company.jsx'
import { Closes } from './screens/Closes.jsx'
import { LEDGER, Ledger } from './screens/Ledger.jsx'
import { ASSISTANTS, AUTHORIZE, Assistants, Authorize } from './screens/Assistants.jsx'
import { WEBHOOKS, Webhooks } from './screens/Webhooks.jsx'
import { DAILY, Daily } from './screens/Daily.jsx'
import { Keys } from './screens/Keys.jsx'
import { SSO, Sso } from './screens/Sso.jsx'
import { Users } from './screens/Users.jsx'
import { Plan } from './screens/Plan.jsx'
import { Activity } from './screens/Activity.jsx'
import { Account } from './screens/Account.jsx'

const screens = {
  inicio: Home,
  // Somebody already signed in who opens the sign-up link has nothing to create.
  [SIGN_UP]: Home,
  [FORGOT]: Home,
  [CHECK]: Check,
  fontes: ({ id, params }) => (id ? <SourceDetail key={id} id={id} /> : <Sources adding={params.has('nova')} connecting={params.get('nova') === 'conexao'} />),
  pagamentos: Payments,
  conciliacoes: ({ id }) => (id ? <RunDetail key={id} id={id} /> : <Runs />),
  achados: ({ id }) => <Findings runId={id} />,
  fechamentos: Closes,
  [LEDGER]: ({ id }) => <Ledger id={id} />,
  [ASSISTANTS]: Assistants,
  [DAILY]: Daily,
  chaves: Keys,
  [WEBHOOKS]: Webhooks,
  usuarios: Users,
  atividade: Activity,
  [SSO]: Sso,
  plano: Plan,
  [COMPANY]: Company,
  conta: Account,
}

function NotFound() {
  return (
    <Page title="Esta tela não existe" lead="O endereço pode ter mudado.">
      <div><LinkButton href="#/">Voltar ao início</LinkButton></div>
    </Page>
  )
}

function Router() {
  const session = useSession()
  const route = useRoute()
  const buying = route.screen === BUY
  const asked = route.screen === AUTHORIZE
  // Somebody who came to buy and has no account yet goes back to it after signing up or in.
  useEffect(() => {
    if (session.status === 'out' && buying) remember(fromParams(route.params))
    const choice = session.status === 'in' && !buying && remembered()
    if (choice) go(BUY, null, toParams(choice))
    // And so does somebody an assistant sent here, who was not signed in.
    if (session.status === 'out' && asked) keep(route.params)
    const waiting = session.status === 'in' && !asked && kept()
    if (waiting) go(AUTHORIZE, null, waiting)
  }, [session.status, buying, asked])
  if (session.status === 'loading') return <div className="gate"><main><Loading label="Abrindo o console" rows={2} /></main></div>
  if (session.status === 'error') return <Gate title="O console não abriu"><Failure error={session.error} onRetry={session.load} /></Gate>
  // The links sent by email work whether or not somebody is signed in here.
  if (route.screen === NEW_PASSWORD) return <NewPassword token={route.id} />
  if (route.screen === CONFIRM) return <ConfirmEmail token={route.id} />
  if (session.status === 'setup') return <FirstAccess />
  if (session.status === 'out') {
    if ((route.screen === SIGN_UP || buying) && session.signupEnabled) return <SignUp />
    if (route.screen === FORGOT && session.emailEnabled) return <Forgot />
    return <SignIn asking={asked} />
  }
  if (buying) return <Checkout {...route} />
  if (asked) return <Authorize />
  const Screen = Object.hasOwn(screens, route.screen) ? screens[route.screen] : NotFound
  return (
    <Shell screen={route.screen}>
      <Screen {...route} />
    </Shell>
  )
}

// Broken shows something to do when a screen fails, instead of an empty page.
class Broken extends Component {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  render() {
    if (!this.state.failed) return this.props.children
    return (
      <Gate title="Esta tela falhou">
        <p className="lead">O erro foi nosso, e o que você já salvou continua salvo.</p>
        <div className="actions">
          <Button kind="solid" onClick={() => window.location.reload()}>Recarregar</Button>
          <Button onClick={() => { window.location.hash = '#/'; window.location.reload() }}>Ir para o início</Button>
        </div>
      </Gate>
    )
  }
}

export default function App() {
  return (
    <Broken>
      <SessionProvider>
        <Router />
      </SessionProvider>
    </Broken>
  )
}
