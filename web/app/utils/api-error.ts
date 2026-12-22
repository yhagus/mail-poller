import { FetchError } from 'ofetch'

type ApiErrorInfo = {
  code: string
  message: string
  details?: Record<string, unknown>
}

/** A failed API request, with a message that can be shown as it is. */
export class ApiError extends Error {
  /** Never changes for the same cause, so pages can compare it. */
  readonly code: string
  /** What else the API said about this code, such as the reason a connection failed. */
  readonly details: Record<string, unknown>
  /** The one field or query parameter that is wrong, or `null` when it's not about one. */
  readonly field: string | null

  constructor({ code, message, details = {} }: ApiErrorInfo) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.details = details
    this.field = typeof details.field === 'string' ? details.field : null
  }
}

/**
 * Turns whatever a request threw into an `ApiError`. It also takes the `error` of
 * `useApiFetch`, where Nuxt wraps the thrown error.
 */
export function readApiError(thrown: unknown): ApiError {
  if (thrown instanceof ApiError) return thrown
  if (thrown instanceof FetchError) return readFetchError(thrown)
  if (thrown instanceof Error && thrown.cause) return readApiError(thrown.cause)
  return new ApiError({ code: 'unexpected_error', message: 'Something went wrong in the dashboard. Reload the page.' })
}

/** The error of a request that got no answer. */
export function unreachableError(): ApiError {
  return new ApiError({
    code: 'unreachable',
    message: 'The service didn\'t answer. Check that it is running, then try again.',
  })
}

function readFetchError({ response, data }: FetchError): ApiError {
  if (!response) return unreachableError()
  const info = readErrorBody(data)
  if (!info) {
    return new ApiError({
      code: 'unexpected_response',
      message: `The service answered with an unexpected error (${response.status}). Try again.`,
    })
  }
  const waitSeconds = Number(response.headers.get('Retry-After'))
  if (info.code === 'rate_limited' && waitSeconds > 0) {
    return new ApiError({ ...info, message: `Too many failed attempts. Try again in ${inMinutes(waitSeconds)}.` })
  }
  return new ApiError(info)
}

/** Reads `{"error": {"code", "message", "details"}}`, the body of every API error. */
function readErrorBody(body: unknown): ApiErrorInfo | null {
  if (!isObject(body) || !isObject(body.error)) return null
  const { code, message, details } = body.error
  if (typeof code !== 'string' || typeof message !== 'string') return null
  return { code, message, details: isObject(details) ? details : {} }
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

function inMinutes(seconds: number): string {
  const minutes = Math.ceil(seconds / 60)
  return minutes === 1 ? '1 minute' : `${minutes} minutes`
}
