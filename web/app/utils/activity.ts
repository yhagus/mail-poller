import type { LocationQuery } from 'vue-router'

/** One entry of the Activity log, as `GET /api/v1/admin/activity` returns it. */
export type ActivityEntry = {
  id: number
  /** When the action ended, in UTC. */
  time: string
  /** `administrator` or `client`. */
  actor: string
  /** The Client that acted, or the one that the administrator acted on. */
  client: { clientId: string, name: string } | null
  action: string
  mailbox: string | null
  /** What the action was narrowed down with, such as a Poll's recipient. */
  filters: Record<string, unknown> | null
  /** `ok`, or the API's error code. */
  outcome: string
  durationMs: number
  sourceAddress: string
}

export type ActivityPage = {
  entries: ActivityEntry[]
  /** Leads to the next older page. `null` on the last one. */
  nextCursor: string | null
}

// The API and the address of the page use the same names.
export const activityFilterNames = ['client', 'mailbox', 'action', 'outcome', 'from', 'to'] as const

/** What the Activity log is narrowed down to. An empty string means "any". */
export type ActivityFilters = Record<typeof activityFilterNames[number], string>

/** Reads the filters from the address of the page. */
export function readActivityFilters(query: LocationQuery): ActivityFilters {
  return {
    client: readParameter(query, 'client'),
    mailbox: readParameter(query, 'mailbox'),
    action: readParameter(query, 'action'),
    outcome: readParameter(query, 'outcome'),
    from: readParameter(query, 'from'),
    to: readParameter(query, 'to'),
  }
}

/** Reads one query parameter. The API accepts each one only once, so the first counts. */
export function readParameter(query: LocationQuery, name: string): string {
  const value = query[name]
  const first = Array.isArray(value) ? value[0] : value
  return first ?? ''
}

/** Leaves out empty parameters, to keep addresses short. */
export function withoutEmpty(parameters: Record<string, string>): Record<string, string> {
  return Object.fromEntries(Object.entries(parameters).filter(([, value]) => value !== ''))
}

// Suggestions for the filters. The API may know more actions and outcomes than these,
// so the page accepts and shows any value.
export const knownActions = [
  'sign_in',
  'sign_out',
  'mailbox_list',
  'mailbox_create',
  'mailbox_read',
  'mailbox_update',
  'mailbox_delete',
  'mailbox_test',
  'client_list',
  'client_create',
  'client_read',
  'client_update',
  'client_secret_replace',
  'client_revoke',
  'bookmark_create',
  'poll',
  'folder_list',
  'message_list',
  'message_read',
]

export const successOutcome = 'ok'

export const knownOutcomes = [
  successOutcome,
  'unauthorized',
  'rate_limited',
  'invalid_request',
  'mailbox_not_found',
  'mailbox_login_rejected',
  'mailbox_unreachable',
  'mailbox_password_unreadable',
  'folder_not_found',
  'message_not_found',
  'client_not_found',
  'client_revoked',
  'bookmark_invalid',
  'poll_timeout',
  'caller_disconnected',
  'internal_error',
]
