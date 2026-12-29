# Plan: ask an AI assistant about your payments

- **Status:** Proposed. Nothing is built.
- **Date:** 2026-12-29
- **Read first:** [ADR-0023](../adr/0023-server-webhooks-and-api.md), because an assistant gets payments under the same rules as an API key.

## What it is

An owner connects Claude or another assistant to **their own PesaCast server**, and asks:

- "Did Mary pay 3,200 today?"
- "Has TLT8J7R2WE arrived?"
- "How much came in this week, per phone?"

The server answers at `https://pay.example.co.ke/mcp`. MCP is the standard that assistants use to reach other systems. It is part of the server everyone already runs, so there is nothing more to host, and payments never pass pesacast.com.

It can only read. It is off until the owner connects something.

## What we found out

Read on 29 December 2026 in the makers' own documentation. None of it has been tried yet.

| | Connects with a key | Connects by signing in (OAuth) |
|---|---|---|
| **Claude** (web, desktop, phone) | **Yes, on every plan.** Free allows one connector of your own | Yes |
| **Claude Code** | Yes | Yes |
| **ChatGPT** | **No** | Yes, set up on the web |

So **a key is enough for Claude**, and signing in is needed only for ChatGPT. That splits the work: a small first release, and a larger second one that can wait until someone asks for it.

- Assistants connect from their makers' computers, not from the owner's. The server needs a public address, which Cloudflare Tunnel and a rented server both give.
- They look like bots. Bot Fight Mode and Cloudflare Access have to be off, as they already must be for phones.
- Claude can't change a key after a connector is added. For a new key, the owner removes the connector and adds it again.
- The standard changed on 28 July 2026: no sessions any more, and apps identify themselves with a web address instead of registering. We build for that version and keep answering older ones.

Sources: [Claude, sign-in for connectors](https://claude.com/docs/connectors/building/authentication), [Claude, adding one](https://claude.com/docs/connectors/custom/remote-mcp), [ChatGPT, custom servers](https://developers.openai.com/api/docs/guides/developer-mode), [ChatGPT, sign-in](https://developers.openai.com/plugins/build/auth), [MCP, authorization](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization).

## What the owner does

1. **Integrations**, then **Connect an assistant**.
2. Choose which numbers it may see. Money going out and balances are off, as for a key.
3. Read what it means: *Names and amounts that the assistant looks up go to the company behind it.* Confirm with the password.
4. The page shows an address and a key, once, and where to enter them in Claude.
5. The page says *Connected* after the first question.

Each assistant is listed with when it was last used, and can be removed. It then gets nothing, at once.

## What it can ask

Four tools. All are marked as read-only, so assistants don't treat them as actions that change something.

| Tool | Answers |
|---|---|
| `find_payment` | Has this M-PESA code arrived? |
| `list_payments` | Payments by name, amount, number and dates. At most 50, and says when there are more |
| `payment_totals` | Sum and count for a period, per day or per number |
| `list_numbers` | The numbers it may see, and when each phone was last heard from |

What matters in the answers:

- **The server adds up, never the assistant.** Language models make mistakes in sums, and this is money.
- **"No message has arrived yet", never "not paid".** The phone may be off, or the message late. The answer says when that phone was last heard from.
- **Every answer about one payment says** that a message is not proof, and that reversals, tills and paybills are not read.
- **Days are days in Kenya**, and "today" is worked out by the server.
- **Totals count money in and money out apart**, and say so when money out is hidden.

## Decisions

These go into ADR-0028 when it is built.

1. **On the owner's server, not on pesacast.com.** A shared service would see everybody's payments.
2. **An assistant is its own kind of access, not an API key.** Its key starts with `pca_` and works only at `/mcp`. A `pck_` key does not work there. So nobody's existing key can be put into an assistant without choosing to, and the list shows which is which.
3. **Read only, for good.** PesaCast can't move money, and an assistant gets no way to change settings, webhooks or people either.
4. **The official Go library** for MCP, in its mode without sessions. The standard is large and still changes. We would otherwise follow every version by hand.
5. **Sign-in, when we build it, is our own.** Owners already sign in to the server. A login service elsewhere would be one more company and one more account.

## Risks

| Risk | What we do |
|---|---|
| Customers' names go to another company | Off by default, said plainly before connecting, only the chosen numbers, at most 50 payments an answer |
| Someone writes instructions into a name, to trick the assistant | It can only read here, and names are sent as data. But an owner may have connected other tools, such as email, to the same assistant. The guide says so |
| The key leaks | Only its hash is stored, it can be removed at once, wrong keys are slowed, and it can't do more than read |
| An assistant answers wrongly | Totals come from the server. The guide says: check the Payments page before you hand over anything large |
| The assistant asks in a loop | The same limit as for a key: 2 requests a second, 120 at once |

## What in today's code needs care

- **`Search` and `Totals` in the store ignore access limits.** They are made for the owner. The tools need versions that take an `Access`, or an assistant could learn about numbers it may not see. Each gets a case in the `apart` test.
- **A restore removes API keys**, because a removed one would work again. It has to remove assistants too: it looks for the kind `key` only.
- **The Go library refuses a request that reaches it over this computer's own address with another name in it**, which is just what a proxy on the same computer sends. That protection is for servers without a key. Ours always asks for one, so we turn it off, with a test.
- **Logs** keep to the listed fields. The library gets no logger, and what was asked is never logged: it often holds a customer's name.
- `/mcp` ignores cookies. A browser that is signed in must not be a way in.

## Releases

### A. Claude, with a key

**0. Try it first** (throwaway). A test server with invented payments, the library, and one tool, reached through a quick tunnel. Connect it to Claude on the web, on a phone and in Claude Code.
*Answers:* does the key work on every one of them, does the version of the standard fit, how much bigger does the server get. If the key doesn't work, release B comes first.

**1. The server side.** The new kind of access, `/mcp`, the four tools, limits, restore, ADR-0028.
*Tests:* an assistant that may see one number learns nothing about another through any tool, including totals and "last heard from"; money out and balances stay hidden; `pck_` and `pca_` don't work in each other's place; a removed key stops at once; the same answers on SQLite and Postgres; totals match the Payments page.

**2. The page and the guide.** *Connect an assistant* in Integrations, in all browsers. On the website, the page "Use an AI assistant" gets a part "Ask about your payments". The security page says what goes where.

**Done when** an owner connects Claude by following only the guide, and gets the right answer to the three questions at the top, on the web and on a phone.

### B. ChatGPT, by signing in

Only when someone asks for it. It opens a new way in to the server, so it is worth a security review of its own.

**3. Signing in for apps.** The standard's discovery files, an approval page and short-lived access.
- An app identifies itself with a web address that our server reads. That request goes through `internal/deliver`, which refuses private addresses.
- The approval page names the app and the website that gets the access, and asks for the password. It warns when an app runs on this computer, because any program can claim to be it.
- Access ends after an hour and renews itself. A renewal that is used twice ends the connection, since one of the two was stolen.
- It needs the public address in Settings, because access is tied to exactly that address.

**4. ChatGPT in the guide**, tried for real.

**Done when** ChatGPT and Claude both connect without a key being copied, and removing one in Integrations ends it at once.

## Not in this plan

- **Changing anything through an assistant.**
- **Alerts through an assistant.** Webhooks and the apps do that.
- **An MCP for the docs** on pesacast.com. Assistants can read the plain-text guides.
- **A listing in Claude's or ChatGPT's directory.** Those are for one service at one address. Here every owner has their own.

## Open questions for you

1. **May the assistant see customers' names?** I recommend yes, with the warning, because "did Mary pay?" needs them. The alternative is a switch that shows only initials.
2. **Is release A enough for now?** I recommend yes. It covers Claude, and B waits until someone wants ChatGPT.
