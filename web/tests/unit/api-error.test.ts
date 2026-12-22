import { FetchError } from 'ofetch'
import { describe, expect, it } from 'vitest'
import { readApiError } from '~/utils/api-error'

function failedRequest(status: number, body: unknown, headers: Record<string, string> = {}): FetchError {
  const response = Object.assign(new Response(null, { status, headers }), { _data: body })
  return Object.assign(new FetchError(`request failed: ${status}`), { response, status, data: body })
}

describe('a failed API request', () => {
  it('tells the code, the message and the field that is wrong', () => {
    const error = readApiError(failedRequest(400, {
      error: { code: 'invalid_request', message: '"host" is required.', details: { field: 'host' } },
    }))

    expect(error).toMatchObject({ code: 'invalid_request', message: '"host" is required.', field: 'host' })
  })

  it('keeps other details for the page that knows them', () => {
    const error = readApiError(failedRequest(502, {
      error: { code: 'mailbox_unreachable', message: 'No answer.', details: { reason: 'certificate' } },
    }))

    expect(error).toMatchObject({ code: 'mailbox_unreachable', field: null, details: { reason: 'certificate' } })
  })

  it('says how long to wait when there were too many attempts', () => {
    const body = { error: { code: 'rate_limited', message: 'Wait for the time in the Retry-After header.' } }

    expect(readApiError(failedRequest(429, body, { 'Retry-After': '1' })).message)
      .toBe('Too many failed attempts. Try again in 1 minute.')
    expect(readApiError(failedRequest(429, body, { 'Retry-After': '841' })).message)
      .toBe('Too many failed attempts. Try again in 15 minutes.')
  })

  it('says that the service is unreachable when no answer came', () => {
    expect(readApiError(new FetchError('fetch failed'))).toMatchObject({
      code: 'unreachable',
      message: 'The service didn\'t answer. Check that it is running, then try again.',
    })
  })

  it('names the status when something other than the API answered', () => {
    expect(readApiError(failedRequest(504, '<html>Gateway timeout</html>'))).toMatchObject({
      code: 'unexpected_response',
      message: 'The service answered with an unexpected error (504). Try again.',
    })
  })
})
