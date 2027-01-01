import { QueryClientProvider, useQuery } from "@tanstack/react-query"
import { createRootRoute, createRoute, createRouter, Navigate, RouterProvider, useParams } from "@tanstack/react-router"
import { StrictMode, useState, type ReactNode } from "react"
import { createRoot } from "react-dom/client"
import type { Business, Person, Session } from "./api"
import { Frame, lastBusiness } from "./components/frame"
import { Account, ChangeEmail, ChangeName, ChangePassword } from "./pages/account"
import { Activity } from "./pages/activity"
import { Alerts, ChooseAlert, RemoveRecipient } from "./pages/alerts"
import { EditAlert, NewAlert } from "./pages/alerts/editor"
import { OneAlert, RemoveAlert } from "./pages/alerts/one"
import { AddBusiness, Businesses, RenameBusiness } from "./pages/businesses"
import { Integrations } from "./pages/integrations"
import { AddKey, RemoveKey } from "./pages/integrations/keys"
import { AddWebhook, EditWebhook, RemoveWebhook, ReplaceSecret } from "./pages/integrations/change"
import { OneWebhook } from "./pages/integrations/webhook"
import { Join } from "./pages/join"
import { Look } from "./pages/look"
import { EditEmail, Email, TurnEmailOff } from "./pages/messages/email"
import { ChangeSender, ChangeSMS, SMS, SMSLimit, TestSMS, TurnSMSOff } from "./pages/messages/sms"
import { Numbers } from "./pages/numbers"
import { AddNumber, ConnectPhone, EditNumber, RemoveNumber } from "./pages/numbers/change"
import { OneNumber } from "./pages/numbers/one"
import { OnePayment } from "./pages/payment"
import { isChosen, Payments, type Chosen } from "./pages/payments"
import { ChangeAddress, DownloadBackup, Settings } from "./pages/settings"
import { FirstBusiness, Setup } from "./pages/setup"
import { CantSignIn, Reset, SignIn } from "./pages/sign-in"
import { Staff } from "./pages/staff"
import { Invite } from "./pages/staff/invite"
import { ChangeAccess, NewPassword, OnePerson, RemovePerson, ResetSecond } from "./pages/staff/person"
import { HowLong, Rule } from "./pages/staff/rule"
import { AddPasskey, MustSetUp, NewCodes, Recovered, RemovePasskey, SetUpTwoStep, TurnTwoStepOff, TwoStep } from "./pages/second"
import { CannotReach, NeedsHttps, NotFound, NotYours, Waiting } from "./pages/states"
import { isOwner, runsNumbers, seesFigures } from "./roles"
import { businesses, queries, session } from "./session"
import "./style.css"
import { showTheme } from "./theme"

showTheme()

const start = { setup: "/setup", signed_out: "/sign-in", signed_in: "/" } as const

/** Shows a page only to someone it is for, and sends others to where they should start. */
function For({ state, children }: { state: Session["state"]; children: ReactNode | ((now: Session) => ReactNode) }) {
  const now = useQuery(session)
  if (now.data) {
    if (now.data.state !== state) return <Navigate to={start[now.data.state]} replace />
    return typeof children === "function" ? children(now.data) : children
  }
  if (now.error) return <CannotReach error={now.error} again={() => void now.refetch()} />
  return <Waiting />
}

type Here = { person: Person; business: Business; all: Business[] }

const owners = (h: Here) => isOwner(h.person)
const managers = (h: Here) => h.business.manage
const connecting = (h: Here) => runsNumbers(h.person)
const figures = (h: Here) => seesFigures(h.person)

/**
 * Shows a page inside the frame. The address says which business it is about; a page that is not
 * about one keeps the last one around it, or none if it is about all of them. With `may`, it is only
 * for some. The server refuses the others anyway.
 */
function Inside({ about = "one", may, children }: { about?: "one" | "you" | "all"; may?: (here: Here) => boolean; children: (here: Here) => ReactNode }) {
  return <For state="signed_in">{(now) => (now.must_set_up ? <MustSetUp /> : now.person && <Chosen person={now.person} about={about} may={may}>{children}</Chosen>)}</For>
}

function Chosen({ person, about, may, children }: { person: Person; about: "one" | "you" | "all"; may?: (here: Here) => boolean; children: (here: Here) => ReactNode }) {
  const all = useQuery(businesses)
  const { business: id } = useParams({ strict: false })
  if (!all.data) return all.error ? <CannotReach error={all.error} again={() => void all.refetch()} /> : <Waiting />
  const first = all.data.find((b) => b.id === lastBusiness()) ?? all.data[0]
  if (!first) return isOwner(person) ? <Navigate to="/setup/business" replace /> : <NotYours />
  if (!id && about === "one") return <Navigate to="/b/$business" params={{ business: first.id }} replace />
  const business = id ? all.data.find((b) => b.id === id) : first
  if (!business) return <NotFound />
  const here = { person, business, all: all.data }
  if (may && !may(here)) return <NotYours />
  return (
    <Frame person={person} business={about === "all" ? undefined : business} all={all.data}>
      <Recovered />
      {children(here)}
    </Frame>
  )
}

/**
 * A page that sets up more than a password. Someone who must do that first sees nothing else yet. It
 * stays the same after that, because recovery codes are shown only once.
 */
function SettingUp({ children }: { children: ReactNode }) {
  return <For state="signed_in">{(now) => now.person && <Setting now={now} person={now.person}>{children}</Setting>}</For>
}

function Setting({ now, person, children }: { now: Session; person: Person; children: ReactNode }) {
  const [must] = useState(!!now.must_set_up)
  return must ? <Frame person={person} all={[]}>{children}</Frame> : <Inside about="you">{() => children}</Inside>
}

const root = createRootRoute({ notFoundComponent: NotFound })
const page = <P extends string>(path: P, component: () => ReactNode) => createRoute({ getParentRoute: () => root, path, component })

const router = createRouter({
  routeTree: root.addChildren([
    page("/", () => <Inside>{() => null}</Inside>),
    createRoute({
      getParentRoute: () => root,
      path: "/b/$business",
      validateSearch: (search): Chosen => (isChosen(search) ? search : {}),
      component: () => <Inside>{({ person, business }) => <Payments key={business.id} person={person} business={business} />}</Inside>,
    }),
    page("/b/$business/payments/$payment", () => <Inside>{(h) => <OnePayment business={h.business} />}</Inside>),
    page("/b/$business/numbers", () => <Inside may={figures}>{(h) => <Numbers key={h.business.id} business={h.business} />}</Inside>),
    page("/b/$business/numbers/new", () => <Inside may={managers}>{(h) => <AddNumber business={h.business} />}</Inside>),
    page("/b/$business/numbers/$number", () => <Inside may={figures}>{(h) => <OneNumber person={h.person} business={h.business} />}</Inside>),
    page("/b/$business/numbers/$number/edit", () => <Inside may={connecting}>{(h) => <EditNumber business={h.business} />}</Inside>),
    page("/b/$business/numbers/$number/phone", () => <Inside may={connecting}>{(h) => <ConnectPhone business={h.business} />}</Inside>),
    page("/b/$business/numbers/$number/remove", () => <Inside may={owners}>{(h) => <RemoveNumber business={h.business} />}</Inside>),
    page("/b/$business/alerts", () => <Inside may={owners}>{(h) => <Alerts key={h.business.id} business={h.business} />}</Inside>),
    page("/b/$business/alerts/new", () => <Inside may={owners}>{(h) => <ChooseAlert business={h.business} />}</Inside>),
    page("/b/$business/alerts/new/$start", () => <Inside may={owners}>{(h) => <NewAlert person={h.person} business={h.business} />}</Inside>),
    page("/b/$business/alerts/people/$recipient/remove", () => <Inside may={owners}>{(h) => <RemoveRecipient business={h.business} />}</Inside>),
    page("/b/$business/alerts/$alert", () => <Inside may={owners}>{(h) => <OneAlert business={h.business} />}</Inside>),
    page("/b/$business/alerts/$alert/edit", () => <Inside may={owners}>{(h) => <EditAlert person={h.person} business={h.business} />}</Inside>),
    page("/b/$business/alerts/$alert/remove", () => <Inside may={owners}>{(h) => <RemoveAlert business={h.business} />}</Inside>),
    page("/b/$business/integrations", () => <Inside may={owners}>{(h) => <Integrations key={h.business.id} business={h.business} />}</Inside>),
    page("/b/$business/integrations/webhooks/new", () => <Inside may={owners}>{(h) => <AddWebhook business={h.business} />}</Inside>),
    page("/b/$business/integrations/webhooks/$webhook", () => <Inside may={owners}>{(h) => <OneWebhook business={h.business} />}</Inside>),
    page("/b/$business/integrations/webhooks/$webhook/edit", () => <Inside may={owners}>{(h) => <EditWebhook business={h.business} />}</Inside>),
    page("/b/$business/integrations/webhooks/$webhook/secret", () => <Inside may={owners}>{(h) => <ReplaceSecret business={h.business} />}</Inside>),
    page("/b/$business/integrations/webhooks/$webhook/remove", () => <Inside may={owners}>{(h) => <RemoveWebhook business={h.business} />}</Inside>),
    page("/b/$business/integrations/keys/new", () => <Inside may={owners}>{(h) => <AddKey business={h.business} />}</Inside>),
    page("/b/$business/integrations/keys/$key/remove", () => <Inside may={owners}>{(h) => <RemoveKey business={h.business} />}</Inside>),
    page("/b/$business/look", () => <Inside may={managers}>{(h) => <Look key={h.business.id} person={h.person} business={h.business} />}</Inside>),
    page("/b/$business/rename", () => <Inside about="all" may={managers}>{(h) => <RenameBusiness business={h.business} />}</Inside>),
    page("/businesses", () => <Inside about="all">{(h) => <Businesses person={h.person} all={h.all} />}</Inside>),
    page("/businesses/new", () => <Inside about="all" may={owners}>{() => <AddBusiness />}</Inside>),
    page("/account", () => <Inside about="you">{(h) => <Account person={h.person} />}</Inside>),
    page("/account/name", () => <Inside about="you">{(h) => <ChangeName person={h.person} />}</Inside>),
    page("/account/email", () => <Inside about="you">{(h) => <ChangeEmail person={h.person} />}</Inside>),
    page("/account/password", () => <Inside about="you">{(h) => <ChangePassword person={h.person} />}</Inside>),
    page("/account/two-step", () => <Inside about="you">{() => <TwoStep />}</Inside>),
    page("/account/two-step/new", () => <SettingUp><SetUpTwoStep /></SettingUp>),
    page("/account/two-step/codes", () => <Inside about="you">{() => <NewCodes />}</Inside>),
    page("/account/two-step/off", () => <Inside about="you">{() => <TurnTwoStepOff />}</Inside>),
    page("/account/passkeys/new", () => <SettingUp><AddPasskey /></SettingUp>),
    page("/account/passkeys/$passkey", () => <Inside about="you">{() => <RemovePasskey />}</Inside>),
    page("/settings", () => <Inside about="you" may={owners}>{() => <Settings />}</Inside>),
    page("/settings/activity", () => <Inside about="you" may={owners}>{() => <Activity />}</Inside>),
    page("/settings/address", () => <Inside about="you" may={owners}>{() => <ChangeAddress />}</Inside>),
    page("/settings/backups/$backup", () => <Inside about="you" may={owners}>{() => <DownloadBackup />}</Inside>),
    page("/settings/email", () => <Inside about="you" may={owners}>{(h) => <Email person={h.person} />}</Inside>),
    page("/settings/email/edit", () => <Inside about="you" may={owners}>{(h) => <EditEmail person={h.person} />}</Inside>),
    page("/settings/email/off", () => <Inside about="you" may={owners}>{() => <TurnEmailOff />}</Inside>),
    page("/settings/sms", () => <Inside about="you" may={owners}>{() => <SMS />}</Inside>),
    page("/settings/sms/edit", () => <Inside about="you" may={owners}>{() => <ChangeSMS />}</Inside>),
    page("/settings/sms/test", () => <Inside about="you" may={owners}>{() => <TestSMS />}</Inside>),
    page("/settings/sms/limit", () => <Inside about="you" may={owners}>{() => <SMSLimit />}</Inside>),
    page("/settings/sms/off", () => <Inside about="you" may={owners}>{() => <TurnSMSOff />}</Inside>),
    page("/settings/sms/sender/$business", () => <Inside about="you" may={owners}>{() => <ChangeSender />}</Inside>),
    page("/settings/staff", () => <Inside about="you" may={owners}>{(h) => <Staff person={h.person} all={h.all} />}</Inside>),
    page("/settings/staff/new", () => <Inside about="you" may={owners}>{(h) => <Invite all={h.all} />}</Inside>),
    page("/settings/staff/how-long", () => <Inside about="you" may={owners}>{() => <HowLong />}</Inside>),
    page("/settings/staff/rule", () => <Inside about="you" may={owners}>{() => <Rule />}</Inside>),
    page("/settings/staff/$person", () => <Inside about="you" may={owners}>{(h) => <OnePerson person={h.person} />}</Inside>),
    page("/settings/staff/$person/access", () => <Inside about="you" may={owners}>{(h) => <ChangeAccess all={h.all} />}</Inside>),
    page("/settings/staff/$person/password", () => <Inside about="you" may={owners}>{() => <NewPassword />}</Inside>),
    page("/settings/staff/$person/sign-in", () => <Inside about="you" may={owners}>{() => <ResetSecond />}</Inside>),
    page("/settings/staff/$person/remove", () => <Inside about="you" may={owners}>{(h) => <RemovePerson all={h.all} />}</Inside>),
    page("/setup", () => <For state="setup"><Setup /></For>),
    page("/setup/business", () => <For state="signed_in">{(now) => (now.must_set_up ? <MustSetUp /> : <FirstBusiness />)}</For>),
    page("/sign-in", () => <For state="signed_out"><SignIn /></For>),
    page("/cant-sign-in", CantSignIn),
    page("/reset", Reset),
    page("/join", Join),
  ]),
  scrollRestoration: true,
  defaultErrorComponent: ({ error }) => <CannotReach error={error} again={() => window.location.reload()} />,
})

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router
  }
  interface HistoryState {
    /** What is searched for. Not in the address, because it can be a customer's name. */
    search?: string
    /** What a change that sent you here did. */
    said?: string
  }
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queries}>
      {/* The session cookie works only over HTTPS, or on this computer itself. */}
      {window.isSecureContext ? <RouterProvider router={router} /> : <NeedsHttps />}
    </QueryClientProvider>
  </StrictMode>,
)
