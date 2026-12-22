import type { LocationQuery } from 'vue-router'

/** A folder of a Mailbox. */
export type Folder = {
  /** The full path on the mail server, such as "Work/Codes". */
  name: string
  /** What the folder is for. Many mail servers don't say, so nothing may depend on it. */
  role: 'inbox' | 'junk' | 'sent' | 'drafts' | 'trash' | 'archive' | null
}

export type FolderList = { folders: Folder[] }

export type MessageAddress = { address: string, name: string | null }

/** What the list of Messages shows. Everything in it was written by the sender. */
export type MessageHeader = {
  /** Only valid within the Message's folder. */
  id: string
  sender: MessageAddress | null
  recipients: MessageAddress[]
  subject: string
  /** When the mail server received it, in UTC. */
  receivedAt: string
}

export type MessagePage = {
  messages: MessageHeader[]
  /** Leads to the next older page. `null` on the last one. */
  nextCursor: string | null
}

export type Message = MessageHeader & { text: string | null, html: string | null }

/** The one-time code found in a Message. */
export type Otp
  = | { status: 'found', value: string, candidates: [] }
    | { status: 'ambiguous', value: null, candidates: string[] }
    | { status: 'none', value: null, candidates: [] }

export type MessageLink = {
  url: string
  /** What the sender wrote on the link, which can say anything. */
  text: string | null
}

export type OpenedMessage = {
  message: Message
  /** The text in the HTML. Only there when the Message has no other text. */
  textFromHtml: string | null
  otp: Otp
  links: MessageLink[]
}

/** The name that every mail server gives to the folder where new Messages arrive. */
const inboxName = 'INBOX'

/** What the page of a Mailbox shows. */
export type MailboxView = {
  folder: string
  /** Where the list starts. An empty string means at the newest Message. */
  cursor: string
  /** The id of the open Message, or an empty string. */
  messageId: string
}

/** Reads what the page of a Mailbox shows from its address. */
export function readMailboxView(query: LocationQuery): MailboxView {
  return {
    folder: readParameter(query, 'folder') || inboxName,
    cursor: readParameter(query, 'cursor'),
    messageId: readParameter(query, 'message'),
  }
}

/** The address of the page of a Mailbox. Without a `view` it shows the Inbox. */
export function mailboxLocation(
  mailboxName: string,
  { folder = '', cursor = '', messageId = '' }: Partial<MailboxView> = {},
): PageLocation {
  return { path: mailboxPath(mailboxName), query: withoutEmpty({ folder, cursor, message: messageId }) }
}

// The API's URLs for what the page shows. Each is also the key of its data, so that the
// page can load the same data again with `refreshNuxtData`.

export function folderListUrl(mailboxName: string): string {
  return `${mailboxPath(mailboxName)}/folders`
}

export function messagePageUrl(mailboxName: string, { folder, cursor }: MailboxView): string {
  return `${mailboxPath(mailboxName)}/messages?${new URLSearchParams(withoutEmpty({ folder, cursor }))}`
}

export function messageUrl(mailboxName: string, { folder, messageId }: MailboxView): string {
  return `${mailboxPath(mailboxName)}/messages/${encodeURIComponent(messageId)}?${new URLSearchParams({ folder })}`
}

/** Shows an address the way emails do, such as "Shop <noreply@shop.example>". */
export function describeAddress({ name, address }: MessageAddress): string {
  return revealDirectionMarks(name ? `${name} <${address}>` : address)
}

/** Names the sender in a list, where there is no room for both the name and the address. */
export function nameSender(sender: MessageAddress | null): string {
  return sender ? revealDirectionMarks(sender.name || sender.address) : 'No sender'
}

export function describeSubject(subject: string): string {
  return revealDirectionMarks(subject.trim()) || 'No subject'
}
