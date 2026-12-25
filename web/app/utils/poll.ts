/** How something ended, for the mark that goes with it. */
export type StatusTone = 'worked' | 'unmatched' | 'failed' | 'unknown'

/** The longest that a Poll can wait. Every lane of the Poll clock is this long. */
export const longestPollSeconds = 120

/** A Poll as the Poll clock draws it. */
export type PollRun = {
  id: number
  time: string
  client: ActivityEntry['client']
  mailbox: string | null
  waitedMs: number
  /** How long the Poll was allowed to wait. `null` when the entry doesn't tell. */
  limitSeconds: number | null
  tone: StatusTone
  /** How it ended, in a few words. For a match that is how long it took. */
  summary: string
  /** What a Message had to have, such as "subject: Your invoice". Empty when any would do. */
  searchedFor: string
  /** Where to go on when it failed. `null` for a match. */
  nextStep: PageLocation | null
}

/** The filters that decide which Message matches. */
const messageFilters = ['recipient', 'sender', 'subject'] as const

/** The outcomes of a Poll other than a match or a timeout. The API may know more than these. */
const outcomeSummaries: Record<string, string> = {
  bookmark_invalid: 'Invalid Bookmark',
  caller_disconnected: 'Caller left',
  folder_not_found: 'No such folder',
  internal_error: 'Service error',
  invalid_request: 'Invalid request',
  mailbox_login_rejected: 'Login rejected',
  mailbox_not_found: 'No such Mailbox',
  mailbox_password_unreadable: 'Password unreadable',
  mailbox_unreachable: 'Server unreachable',
  rate_limited: 'Too many attempts',
  unauthorized: 'Unauthorized',
}

/** Tells how serious the outcome of an entry in the Activity log is. */
export function outcomeTone(outcome: string): StatusTone {
  switch (outcome) {
    case successOutcome:
      return 'worked'
    case 'poll_timeout':
      return 'unmatched'
    case 'caller_disconnected':
      return 'unknown'
  }
  return 'failed'
}

/** Reads what the Poll clock shows from the Poll's entry in the Activity log. */
export function readPollRun(entry: ActivityEntry): PollRun {
  const { id, time, client, mailbox, filters, outcome, durationMs } = entry
  const limit = filters?.timeoutSeconds
  const limitSeconds = typeof limit === 'number' ? limit : null
  return {
    id,
    time,
    client,
    mailbox,
    waitedMs: durationMs,
    limitSeconds,
    tone: outcomeTone(outcome),
    summary: summarizePoll(outcome, durationMs, limitSeconds),
    searchedFor: messageFilters.filter(name => filters?.[name]).map(name => `${name}: ${filters?.[name]}`).join(', '),
    nextStep: findNextStep(entry),
  }
}

/** Leads to the Mailbox's settings when a new password helps, or else to the same failures in the Activity log. */
function findNextStep({ client, mailbox, outcome }: ActivityEntry): PageLocation | null {
  if (outcome === successOutcome) return null
  if (mailbox && ['mailbox_login_rejected', 'mailbox_password_unreadable'].includes(outcome)) {
    return { path: mailboxSettingsPath(mailbox), query: {} }
  }
  return {
    path: '/activity',
    query: withoutEmpty({ client: client?.clientId ?? '', mailbox: mailbox ?? '', action: 'poll', outcome }),
  }
}

function summarizePoll(outcome: string, durationMs: number, limitSeconds: number | null): string {
  if (outcome === successOutcome) return formatDuration(durationMs)
  if (outcome === 'poll_timeout') return `No match in ${limitSeconds ?? Math.round(durationMs / 1000)} s`
  return outcomeSummaries[outcome] ?? outcome
}
