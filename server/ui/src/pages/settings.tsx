import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { useState, type ReactNode } from "react"
import { address, ask, type Backup, type Settings as All } from "../api"
import { Act } from "../components/act"
import { Form } from "../components/form"
import { Heading, Line, Lines, Logo, Panel, Part, Said, Up, Warn } from "../components/frame"
import { Again, Globe, History, Mail, Message, People as PeopleIcon, Save, Shop } from "../components/icons"
import { Command } from "../components/page"
import { Button, ButtonLink } from "../components/ui/button"
import { CheckRow } from "../components/ui/checkbox"
import { Segments } from "../components/ui/segments"
import { count, fileSize, lastContact } from "../format"
import { businesses, messages, people, queries, settings } from "../session"
import { chooseTheme, theme } from "../theme"
import { nearLimit, trouble } from "./messages/words"
import { Trouble } from "./states"

// Not in the page's address: the server would look for a file with that name.
const ending = /\.db$/
const guide = "https://pesacast.com/docs/server-care#put-a-backup-back"
const howToUpdate = "https://pesacast.com/docs/server-care#update-it"

export function Settings() {
  const now = useQuery(settings)
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-6">
      <Said />
      <Heading title="Settings" text="For this server and every business on it." />
      {now.data ? (
        <>
          {now.data.updates.newer && (
            <Panel>
              <Line icon={<Again />} title={`PesaCast ${now.data.updates.latest} is out`} text={`This server has ${now.data.version}`}>
                <ButtonLink size="small">
                  <a href={howToUpdate} target="_blank" rel="noreferrer">
                    How to update
                  </a>
                </ButtonLink>
              </Line>
            </Panel>
          )}
          <Messages />
          <People />
          <Appearance />
          <Backups all={now.data} />
          <Key />
          <Address all={now.data} />
          <Log />
          <Updates all={now.data} />
        </>
      ) : now.error ? (
        <Trouble error={now.error} again={() => void now.refetch()} />
      ) : (
        <div role="status" aria-label="Loading settings" className="wait bone h-[136px] rounded-2xl" />
      )}
    </main>
  )
}

function Messages() {
  const { data, error } = useQuery(messages)
  return (
    <Part title="Email and SMS">
      <Lines label="Email and SMS">
        <li>
          <Line icon={<Mail />} warn={!!data?.email && !!trouble(data.email)} title="Email" text={data ? (data.email ? (trouble(data.email) ?? `From ${data.email.from}`) : "Not set up. Can send staff invites") : error ? "Could not be shown" : undefined}>
            <ButtonLink size="small">
              <Link to="/settings/email">{data?.email ? "Manage" : "Set up"}<span className="sr-only"> email</span></Link>
            </ButtonLink>
          </Line>
        </li>
        <li>
          <Line icon={<Message />} warn={!!data?.sms && !!(trouble(data.sms) ?? nearLimit(data.sms))} title="SMS" text={data ? (data.sms ? (trouble(data.sms) ?? nearLimit(data.sms) ?? `Through ${new URL(data.sms.url).hostname}`) : "Not set up") : error ? "Could not be shown" : undefined}>
            <ButtonLink size="small">
              <Link to="/settings/sms">{data?.sms ? "Manage" : "Set up"}<span className="sr-only"> SMS</span></Link>
            </ButtonLink>
          </Line>
        </li>
      </Lines>
      <p className="px-1 text-[13px] text-muted">Used only for what you turn on. Your provider bills you, not PesaCast.</p>
    </Part>
  )
}

function People() {
  const { data } = useQuery(people)
  return (
    <Part title="Staff">
      <Panel>
        <Line
          icon={<PeopleIcon />}
          warn={!!data?.connect_again.length}
          title={!data ? "Who can sign in" : data.people.length === 1 ? "Only you" : `${data.people.length} people`}
          text={!data ? undefined : data.connect_again.length ? `${count(data.connect_again.length, "phone")} to connect again` : data.invites.length ? `${count(data.invites.length, "invite")} waiting` : data.people.length === 1 ? "Invite others to see payments" : "Who can sign in, and what they see"}
        >
          <ButtonLink size="small">
            <Link to="/settings/staff">Manage<span className="sr-only"> staff</span></Link>
          </ButtonLink>
        </Line>
      </Panel>
    </Part>
  )
}

const themes = [
  ["auto", "Automatic"],
  ["light", "Light"],
  ["dark", "Dark"],
] as const

function Appearance() {
  const [now, setNow] = useState(theme)
  const all = useQuery(businesses)
  return (
    <Part title="Appearance">
      <Panel>
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-3 px-4 py-3">
          <div>
            <p className="font-medium">Theme</p>
            <p className="text-[13px] text-muted">In this browser. Automatic follows your device.</p>
          </div>
          <Segments
            label="Theme"
            items={themes}
            value={now}
            onPick={(next) => {
              chooseTheme(next)
              setNow(next)
            }}
          />
        </div>
      </Panel>
      <Lines label="Logos and colors">
        {all.data?.map((b) => (
          <li key={b.id}>
            <Line icon={b.logo ? <Logo of={b} size={40} /> : <Shop />} title={b.name} text="Logo and color">
              <ButtonLink size="small">
                <Link to="/b/$business/look" params={{ business: b.id }}>
                  Change<span className="sr-only"> the logo and color of {b.name}</span>
                </Link>
              </ButtonLink>
            </Line>
          </li>
        ))}
      </Lines>
    </Part>
  )
}

const Text = ({ children }: { children: ReactNode }) => <p className="px-1 text-muted">{children}</p>

function Backups({ all: { backups, backup_problem } }: { all: All }) {
  const [every, showEvery] = useState(false)
  const [made, setMade] = useState(false)
  return (
    <Part title="Backups">
      <Text>Made every night at 3 AM and kept for 7 days on this server. If the server breaks they go with it, so keep a copy on another computer.</Text>
      {backup_problem && (
        <Warn>
          The last backup failed. {backup_problem === "no_space" ? "The server does not have enough free space." : "Look at the server’s log to see why."}
        </Warn>
      )}
      {backups.length > 0 ? (
        <Lines label="Backups">
          {backups.slice(0, every ? undefined : 1).map((b) => (
            <li key={b.name}>
              <Line icon={<Save />} title={when(b)} text={fileSize(b.size)}>
                <ButtonLink size="small">
                  <Link to="/settings/backups/$backup" params={{ backup: b.name.replace(ending, "") }}>
                    Download<span className="sr-only"> the backup from {lastContact(b.at)}</span>
                  </Link>
                </ButtonLink>
              </Line>
            </li>
          ))}
        </Lines>
      ) : (
        <Panel>
          <Line icon={<Save />} title="No backups yet" text="The first one is made within a few minutes." />
        </Panel>
      )}
      <div className="flex flex-wrap gap-2.5 *:w-auto">
        <Act
          look="raised"
          act={async () => {
            setMade(false)
            await ask("post", "/api/backups").finally(() => queries.invalidateQueries(settings))
            setMade(true)
          }}
        >
          Back up now
        </Act>
        {backups.length > 1 && !every && (
          <Button look="raised" onClick={() => showEvery(true)}>
            Show earlier backups
          </Button>
        )}
        <p role="status" className="self-center font-medium text-green empty:hidden">
          {made && "Backup made."}
        </p>
      </div>
    </Part>
  )
}

const when = (b: Backup) => {
  const at = lastContact(b.at)
  return at.charAt(0).toUpperCase() + at.slice(1)
}

function Key() {
  return (
    <Part title="The key to your backups">
      <Panel>
        <div className="grid gap-3 p-5">
          <p>
            Phones work with a restored backup only if you also have the server’s key file, <code className="font-mono text-[13px]">secret.key</code>. Copy it once, and keep it apart from the backups. It is not inside them.
          </p>
          <Command>docker compose cp server:/data/secret.key .</Command>
          <p className="text-[13px] text-muted">If you lose it you keep your payments, but every phone has to be connected again.</p>
        </div>
      </Panel>
      <Text>
        A backup is put back on the server itself.{" "}
        <a href={guide} target="_blank" rel="noreferrer" className="font-medium text-accent underline underline-offset-2">
          How to restore a backup
        </a>
      </Text>
    </Part>
  )
}

function Address({ all }: { all: All }) {
  return (
    <Part title="Address">
      <Panel>
        <Line
          icon={<Globe />}
          warn={!all.address}
          title={all.address || "No address yet"}
          text={all.address_fixed ? "Where phones reach this server. Set on the server itself, with PESACAST_DOMAIN or PESACAST_PUBLIC_URL." : all.address ? "Where phones reach this server" : "Phones need one that starts with https://"}
        >
          {!all.address_fixed && (
            <ButtonLink size="small">
              <Link to="/settings/address">
                {all.address ? "Change" : "Add"}
                <span className="sr-only"> address</span>
              </Link>
            </ButtonLink>
          )}
        </Line>
      </Panel>
    </Part>
  )
}

function Log() {
  return (
    <Part title="Activity">
      <Panel>
        <Line icon={<History />} title="Activity log" text="Who signed in, and who changed what">
          <ButtonLink size="small">
            <Link to="/settings/activity">
              View<span className="sr-only"> the activity log</span>
            </Link>
          </ButtonLink>
        </Line>
      </Panel>
    </Part>
  )
}

function Updates({ all: { version, database, updates } }: { all: All }) {
  const { latest, newer, checked_at, failed } = updates
  const reload = () => queries.invalidateQueries(settings)
  const [problem, setProblem] = useState("")
  // Shown before the server answered, so that the mark follows the finger.
  const [automatic, setAutomatic] = useState(updates.automatic)
  return (
    <Part title="Updates">
      <Panel>
        <Line
          icon={<Again />}
          title={`PesaCast ${version}`}
          text={
            <span role="status">
              {failed ? "GitHub did not answer. " : newer ? `Version ${latest} is out. ` : latest && latest === version ? "This is the newest version. " : latest ? `The newest release is ${latest}. ` : ""}
              {checked_at ? `Checked ${lastContact(checked_at)}` : "Not checked yet"}
            </span>
          }
        >
          <Button
            size="small"
            look="plain"
            pendingAnnouncement="Checking"
            onClick={async () => {
              setProblem("")
              await ask("post", "/api/settings/updates/check").catch(() => setProblem("Your server did not answer. Try again."))
              await reload()
            }}
          >
            Check now
          </Button>
        </Line>
        <div className="border-t border-line px-4 py-2">
          <CheckRow
            label="Check automatically"
            hint="Asks GitHub every 6 hours. It never updates by itself."
            checked={automatic}
            onChange={(next) => {
              setProblem("")
              setAutomatic(next)
              ask("post", "/api/settings/updates", { automatic: next })
                .catch(() => {
                  setAutomatic(!next)
                  setProblem("That could not be saved. Try again.")
                })
                .finally(reload)
            }}
          />
          <p role="alert" className="text-sm text-bad empty:hidden">
            {problem}
          </p>
        </div>
      </Panel>
      <Text>
        The payments are in {database === "sqlite" ? "SQLite" : "Postgres"}.{" "}
        <a href={howToUpdate} target="_blank" rel="noreferrer" className="font-medium text-accent underline underline-offset-2">
          How to update
        </a>
      </Text>
    </Part>
  )
}

export const current = { name: "current" as const, label: "Current password", type: "password", autoComplete: "current-password", missing: "Enter your current password." }

function Change({ title, text, children }: { title: string; text: string; children?: ReactNode }) {
  return (
    <main className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <Up>
        <Link to="/settings">Settings</Link>
      </Up>
      <Heading title={title} text={text} />
      {children}
    </main>
  )
}

export function DownloadBackup() {
  const name = useParams({ from: "/settings/backups/$backup" }).backup + ".db"
  const now = useQuery(settings)
  const go = useNavigate()
  const backup = now.data?.backups.find((b) => b.name === name)
  if (now.data && !backup) return <Change title="This backup is gone" text="A newer one has taken its place." />
  return (
    <Change title="Download a backup" text={backup ? `From ${lastContact(backup.at)}, ${fileSize(backup.size)}` : ""}>
      <Panel>
        <div className="grid gap-4 p-5">
          <p>It holds every payment, with names and amounts. Keep it private.</p>
          <Form
            fields={[current]}
            button="Download"
            cancel={<Link to="/settings">Cancel</Link>}
            send={async (form) => {
              await ask("post", "/api/account/confirm", form)
              const link = document.createElement("a")
              link.href = address("/api/backups/{backup}", { in: { backup: name } })
              link.download = name
              link.click()
              await go({ to: "/settings", state: { said: "Download started. Keep the file on another computer." } })
            }}
          />
        </div>
      </Panel>
    </Change>
  )
}

export function ChangeAddress() {
  const now = useQuery(settings)
  const go = useNavigate()
  if (!now.data) return now.error ? <Trouble error={now.error} again={() => void now.refetch()} /> : null
  return (
    <Change title={now.data.address ? "Change the address" : "Add the address"} text="Where phones reach this server from the internet.">
      {now.data.address && <Warn>Connected phones keep using the old address. Keep it working until you have connected each phone again, or payments can be lost.</Warn>}
      {now.data.passkeys > 0 && <Warn>Passkeys work only at the old address. {now.data.passkeys === 1 ? "1 person has" : `${now.data.passkeys} people have`} to add a new one, and sign in with a password until then.</Warn>}
      <Panel>
        <div className="p-5">
          <Form
            fields={[{ name: "address", label: "Address", inputMode: "url", autoComplete: "off", autoCapitalize: "none", spellCheck: false, defaultValue: now.data.address, hint: "Like https://pay.example.co.ke", missing: "Enter the address." }, current]}
            button="Save"
            cancel={<Link to="/settings">Cancel</Link>}
            send={async (form) => {
              await ask("post", "/api/settings/address", form)
              await queries.invalidateQueries(settings)
              await go({ to: "/settings", state: { said: "Address saved. Phones you connect from now on will use it." }, replace: true })
            }}
          />
        </div>
      </Panel>
    </Change>
  )
}
