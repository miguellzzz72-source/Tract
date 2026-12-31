import { SessionProvider, useSession } from './session.jsx'
import { useRoute } from './router.js'
import { Shell } from './ui/Shell.jsx'
import { Failure, LinkButton, Loading, Page } from './ui/parts.jsx'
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
import { Closes } from './screens/Closes.jsx'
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
  fontes: ({ id, params }) => (id ? <SourceDetail key={id} id={id} /> : <Sources adding={params.has('nova')} />),
  pagamentos: Payments,
  conciliacoes: ({ id }) => (id ? <RunDetail key={id} id={id} /> : <Runs />),
  achados: ({ id }) => <Findings runId={id} />,
  fechamentos: Closes,
  chaves: Keys,
  usuarios: Users,
  atividade: Activity,
  [SSO]: Sso,
  plano: Plan,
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
  if (session.status === 'loading') return <div className="gate"><main><Loading label="Abrindo o console" rows={2} /></main></div>
  if (session.status === 'error') return <Gate title="O console não abriu"><Failure error={session.error} onRetry={session.load} /></Gate>
  // The links sent by email work whether or not somebody is signed in here.
  if (route.screen === NEW_PASSWORD) return <NewPassword token={route.id} />
  if (route.screen === CONFIRM) return <ConfirmEmail token={route.id} />
  if (session.status === 'setup') return <FirstAccess />
  if (session.status === 'out') {
    if (route.screen === SIGN_UP && session.signupEnabled) return <SignUp />
    if (route.screen === FORGOT && session.emailEnabled) return <Forgot />
    return <SignIn />
  }
  const Screen = Object.hasOwn(screens, route.screen) ? screens[route.screen] : NotFound
  return (
    <Shell screen={route.screen}>
      <Screen {...route} />
    </Shell>
  )
}

export default function App() {
  return (
    <SessionProvider>
      <Router />
    </SessionProvider>
  )
}
