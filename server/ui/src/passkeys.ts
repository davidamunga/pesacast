import { Refusal, type Asked } from "./api"

/** Whether this browser can use passkeys at this address. The server says at which they work. */
export function passkeysWork(at?: string) {
  return !!at && new URL(at).origin === window.location.origin && canUse
}

// Browsers from before 2025 cannot read what the server sends.
const canUse = typeof PublicKeyCredential === "function" && "parseCreationOptionsFromJSON" in PublicKeyCredential

/** Lets the browser make a passkey, or use one, and returns what the server wants to see. */
export const makePasskey = (asked: Asked) =>
  answer(asked, () => navigator.credentials.create({ publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(asked.options as unknown as PublicKeyCredentialCreationOptionsJSON) }))

export const askPasskey = (asked: Asked) =>
  answer(asked, () => navigator.credentials.get({ publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(asked.options as unknown as PublicKeyCredentialRequestOptionsJSON) }))

async function answer({ ticket }: Asked, ask: () => Promise<Credential | null>) {
  try {
    const made = (await ask()) as PublicKeyCredential
    return { ticket, answer: made.toJSON() as Record<string, never> }
  } catch (error) {
    if (error instanceof DOMException && error.name === "InvalidStateError") throw new Refusal("no_answer", "This device already has a passkey for you.")
    // Browsers do not say whether you closed it, or have none.
    throw new Refusal("no_answer", "No passkey was used. Try again.")
  }
}
